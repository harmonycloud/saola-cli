/*
Copyright 2025 The OpenSaola Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package packagevalidator

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func validFiles(template string) map[string][]byte {
	return map[string][]byte{
		"metadata.yaml": []byte("name: testpkg\nversion: \"1.0.0\"\n"),
		"configurations/config.yaml": []byte(`apiVersion: middleware.cn/v1
kind: MiddlewareConfiguration
metadata:
  name: test-config
spec:
  template: |
` + indent(template, "    ")),
	}
}

func indent(text, prefix string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if line == "" {
			continue
		}
		lines[i] = prefix + line
	}
	return strings.Join(lines, "\n")
}

func TestValidateFilesValidConfigurationTemplate(t *testing.T) {
	files := validFiles(`apiVersion: v1
kind: ConfigMap
metadata:
  name: "{{ .Globe.Name }}"
  labels:
{{- toYaml .Globe.Labels | nindent 4 }}
data:
  ok: "true"
`)

	result, err := ValidateFiles(files)
	if err != nil {
		t.Fatalf("expected valid package files, got %v", err)
	}
	if result.Templates != 1 {
		t.Fatalf("expected 1 rendered template, got %d", result.Templates)
	}
}

func TestValidateFilesAllowsConditionallyEmptyConfigurationTemplate(t *testing.T) {
	files := validFiles(`{{- if .Values.enabled }}
apiVersion: v1
kind: ConfigMap
metadata:
  name: "{{ .Globe.Name }}"
{{- end }}
`)

	result, err := ValidateFiles(files)
	if err != nil {
		t.Fatalf("expected conditionally empty template to be valid, got %v", err)
	}
	if result.Templates != 1 {
		t.Fatalf("expected 1 rendered template, got %d", result.Templates)
	}
}

func TestValidateFilesRejectsUnconditionalEmptyRender(t *testing.T) {
	files := validFiles(`{{/* no rendered manifest */}}
`)

	_, err := ValidateFiles(files)
	if err == nil {
		t.Fatal("expected validation error")
	}
	if !strings.Contains(err.Error(), "rendered spec.template is empty") {
		t.Fatalf("expected empty rendered template error, got %v", err)
	}
}

func TestValidateFilesRejectsTemplateParseError(t *testing.T) {
	files := validFiles(`apiVersion: v1
kind: ConfigMap
metadata:
  name: "{{ .Globe.Name }}"
data:
  skills.list: |
  {{- .with .Values.skillsList }}
  {{- toYaml . | nindent 4 }}
  {{- end }}
`)

	_, err := ValidateFiles(files)
	if err == nil {
		t.Fatal("expected validation error")
	}
	if !strings.Contains(err.Error(), "unexpected {{end}}") {
		t.Fatalf("expected template parse error, got %v", err)
	}
}

func TestValidateFilesRejectsRenderedYAMLError(t *testing.T) {
	files := validFiles(`apiVersion: v1
kind: ConfigMap
metadata:
  name: "{{ .Globe.Name }}"
  labels: {{ .Globe.Labels }}
data:
  ok: "true"
`)

	_, err := ValidateFiles(files)
	if err == nil {
		t.Fatal("expected validation error")
	}
	if !strings.Contains(err.Error(), "metadata.labels must be a map") {
		t.Fatalf("expected rendered metadata.labels error, got %v", err)
	}
}

func TestValidateFilesRequiresMetadata(t *testing.T) {
	_, err := ValidateFiles(map[string][]byte{
		"configurations/config.yaml": []byte("apiVersion: v1\nkind: ConfigMap\n"),
	})
	if err == nil {
		t.Fatal("expected validation error")
	}
	if !strings.Contains(err.Error(), "metadata.yaml is required") {
		t.Fatalf("expected metadata error, got %v", err)
	}
}

func TestValidateDirReadsPackageFiles(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "metadata.yaml"), []byte("name: testpkg\nversion: \"1.0.0\"\n"), 0o644); err != nil {
		t.Fatalf("write metadata: %v", err)
	}
	configDir := filepath.Join(dir, "configurations")
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		t.Fatalf("mkdir configurations: %v", err)
	}
	if err := os.WriteFile(filepath.Join(configDir, "config.yaml"), validFiles(`apiVersion: v1
kind: ConfigMap
metadata:
  name: "{{ .Globe.Name }}"
`)["configurations/config.yaml"], 0o644); err != nil {
		t.Fatalf("write configuration: %v", err)
	}

	if _, err := ValidateDir(dir); err != nil {
		t.Fatalf("expected directory to validate, got %v", err)
	}
}

func TestValidateFilesResolvesBaselineInputsSeparately(t *testing.T) {
	files := validFiles(`apiVersion: v1
kind: ConfigMap
metadata:
  name: {{ .Values.label | quote }}
data:
  version: {{ semverCompare ">=1.0.0" .Values.version | quote }}
  password: "{{ .Values.password }}"
`)
	baseline := `apiVersion: middleware.cn/v1
kind: MiddlewareBaseline
metadata: {name: sample}
spec:
  necessary:
    version: '{"type":"version","default":"8.2.8"}'
    password: '{"type":"password","required":true}'
  parameters:
    version: "{{ .Necessary.version }}"
    pods:
      - password: '"{{ .Necessary.password }}"'
  configurations:
    - name: test-config
      values:
        label: "{{ .Globe.Name }}"
        version: "{{ .Parameters.version }}"
        password: '"{{ (index .Parameters.pods 0).password }}"'
`
	files["baselines/a.yaml"] = []byte(baseline)
	files["baselines/b.yaml"] = []byte(strings.Replace(baseline, "name: sample", "name: alternate", 1))
	if _, err := ValidateFiles(files); err != nil {
		t.Fatal(err)
	}
	files["baselines/a.yaml"] = []byte(strings.Replace(baseline, "8.2.8", "invalid", 1))
	_, err := ValidateFiles(files)
	if err == nil || !strings.Contains(err.Error(), "invalid semantic version") || !strings.Contains(err.Error(), "baselines/a.yaml") {
		t.Fatalf("expected the invalid baseline to be identified: %v", err)
	}
}

func TestValidateFilesReportsRequiredInputFromPreAction(t *testing.T) {
	files := validFiles(`apiVersion: v1
kind: ConfigMap
metadata: {name: '{{ required "need runtime input" .Values.fingerprint }}'}
`)
	files["baselines/a.yaml"] = []byte(`kind: MiddlewareBaseline
metadata: {name: standard}
spec:
  configurations: [{name: test-config}]
  preActions: [{name: prepare}]
`)
	action := `kind: MiddlewareActionBaseline
metadata: {name: prepare}
spec:
  steps:
    - type: KubectlEdit
      cue: |
        output: {spec: {configurations: [{name: "test-config", values: {fingerprint: fp}}]}}
`
	path := "actions/prepare.yaml"
	files[path] = []byte(action)
	r, err := ValidateFiles(files)
	if err != nil || len(r.Deferred) != 1 {
		t.Fatalf("runtime-produced values should be reported: %+v, %v", r, err)
	}
	files[path] = []byte(strings.Replace(action, "test-config", "unrelated", 1))
	if _, err := ValidateFiles(files); err == nil {
		t.Fatal("an unrelated PreAction must not hide a missing required value")
	}
}

func TestEmbeddedChartAndUnboundConfiguration(t *testing.T) {
	files := validFiles(`apiVersion: v1
kind: Secret
metadata: {name: example}
stringData: {token: '{{ .Values.token }}'}
`)
	files["vendor/example/Chart.yaml"] = []byte("apiVersion: v2\nname: example\nversion: 1.0.0")
	files["vendor/example/templates/raw.yaml"] = []byte("{{- if .Values.enabled }}\napiVersion: v1\n{{- end }}")
	result, err := ValidateFiles(files)
	if err != nil || len(result.Deferred) != 1 || result.Files != 3 {
		t.Fatalf("unexpected validation: %+v, %v", result, err)
	}
	files["baselines/broken.yaml"] = files["vendor/example/templates/raw.yaml"]
	if _, err := ValidateFiles(files); err == nil {
		t.Fatal("malformed package definition must still fail")
	}
}

func TestDuplicatePublishedDefinitions(t *testing.T) {
	doc := func(kind, name string) string {
		text := "apiVersion: middleware.cn/v1\nkind: " + kind + "\nmetadata: {name: " + name + "}\n"
		if kind == "MiddlewareConfiguration" {
			text += "spec:\n  template: |\n    apiVersion: v1\n    kind: ConfigMap\n    metadata: {name: config}\n"
		}
		return text
	}
	files := map[string][]byte{
		"metadata.yaml":               []byte("name: testpkg\nversion: v1\n"),
		"actions/both.yaml":           []byte(doc("MiddlewareActionBaseline", "shared") + "---\n" + doc("MiddlewareActionBaseline", "shared")),
		"baselines/pair.yaml":         []byte(doc("MiddlewareBaseline", "shared") + "---\n" + doc("MiddlewareOperatorBaseline", "shared")),
		"configurations/service.yaml": []byte(doc("MiddlewareConfiguration", "service")),
		"crds/wrapper.yml":            []byte(doc("MiddlewareConfiguration", "service")),
		"examples/service.yaml":       []byte(doc("MiddlewareConfiguration", "service")),
	}
	_, err := ValidateFiles(files)
	var result *Error
	if !errors.As(err, &result) || len(result.Issues) != 2 {
		t.Fatalf("expected only the two repeated definitions, got %v", err)
	}
	for _, origin := range []string{"actions/both.yaml#doc1", "actions/both.yaml#doc2", "configurations/service.yaml#doc1", "crds/wrapper.yml#doc1"} {
		if !strings.Contains(err.Error(), origin) {
			t.Errorf("missing origin %q in %v", origin, err)
		}
	}
}

func TestValidateFormBaseline(t *testing.T) {
	files := validFiles(`apiVersion: v1
kind: ConfigMap
metadata: {name: '{{ .Values.name }}'}
`)
	const baseline = `apiVersion: middleware.cn/v1
kind: MiddlewareBaseline
metadata: {name: new-form}
spec:
  necessary:
    schema: {type: object}
    uiSchema: {}
    count:
      schema: {type: integer, minimum: 0, default: 0}
    resource:
      schema: {type: object}
      volumes:
        schema:
          type: array
          minItems: 2
          items:
            type: object
            properties:
              size: {type: string, pattern: '^[0-9]+Gi$'}
  parameters:
    size: '{{ index .Necessary.resource.volumes 1 "size" }}'
    count: '{{ if eq .Necessary.count 0 }}zero{{ end }}'
`
	const key = "baselines/array.yaml"
	files[key] = []byte(baseline + `  configurations:
    - name: test-config
      values:
        name: "{{ .Parameters.count }}-{{ .Parameters.size }}"
`)
	if _, err := ValidateFiles(files); err != nil {
		t.Fatal(err)
	}
	// Schema errors are still actionable if the baseline has no configurations.
	files[key] = []byte(strings.Replace(baseline, "default: 0", "default: -1", 1))
	if _, err := ValidateFiles(files); err == nil || !strings.Contains(err.Error(), key) || !strings.Contains(err.Error(), "spec.necessary.count") {
		t.Fatalf("unexpected default error: %v", err)
	}
}
