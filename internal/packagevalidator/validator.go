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
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	zeusv1 "github.com/harmonycloud/opensaola/api/v1"
	"github.com/harmonycloud/saola-cli/internal/necessary"
	"github.com/harmonycloud/saola-cli/internal/packager"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	utilyaml "k8s.io/apimachinery/pkg/util/yaml"
	"sigs.k8s.io/yaml"
)

// Result summarizes a package validation run.
//
// Result 汇总一次包校验结果。
type Result struct {
	Files     int     `json:"files" yaml:"files"`
	Documents int     `json:"documents" yaml:"documents"`
	Templates int     `json:"templates" yaml:"templates"`
	Deferred  []Issue `json:"deferred,omitempty" yaml:"deferred,omitempty"`
}

// Issue describes one validation failure.
//
// Issue 表示一个具体的校验失败。
type Issue struct {
	Path     string `json:"path" yaml:"path"`
	Document int    `json:"document,omitempty" yaml:"document,omitempty"`
	Message  string `json:"message" yaml:"message"`
}

// Error aggregates all validation issues.
//
// Error 聚合所有校验问题。
type Error struct {
	Issues []Issue `json:"issues" yaml:"issues"`
}

func (e *Error) Error() string {
	if e == nil || len(e.Issues) == 0 {
		return "package validation failed"
	}
	if len(e.Issues) == 1 {
		issue := e.Issues[0]
		return fmt.Sprintf("package validation failed: %s: %s", issue.location(), issue.Message)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "package validation failed with %d issues:", len(e.Issues))
	for _, issue := range e.Issues {
		fmt.Fprintf(&b, "\n  - %s: %s", issue.location(), issue.Message)
	}
	return b.String()
}

func (i Issue) location() string {
	if i.Document > 0 {
		return fmt.Sprintf("%s#doc%d", i.Path, i.Document)
	}
	return i.Path
}

type baselineContext struct {
	preActions []zeusv1.PreAction
	source     string
	values     templateValues
}

type configurationTemplate struct {
	path     string
	document int
	name     string
	template string
}

// ValidateDir validates a local middleware package directory.
//
// ValidateDir 校验本地中间件包目录。
func ValidateDir(dir string) (*Result, error) {
	files, err := readPackageFiles(dir)
	if err != nil {
		return nil, err
	}
	return ValidateFiles(files)
}

// ValidateFiles validates package files keyed by their package-relative path.
//
// ValidateFiles 校验以包内相对路径索引的文件内容。
func ValidateFiles(files map[string][]byte) (*Result, error) {
	validator := &validator{
		files:                files,
		definitions:          map[[2]string]Issue{},
		result:               &Result{},
		valuesByConfig:       map[string][]baselineContext{},
		configurationWriters: map[string][]string{},
	}
	validator.validateMetadata()
	validator.validateYAMLFiles()
	validator.validateConfigurationTemplates()
	if len(validator.issues) > 0 {
		return validator.result, &Error{Issues: validator.issues}
	}
	return validator.result, nil
}

type validator struct {
	definitions          map[[2]string]Issue
	files                map[string][]byte
	result               *Result
	configurations       []configurationTemplate
	valuesByConfig       map[string][]baselineContext
	configurationWriters map[string][]string
	issues               []Issue
}

func readPackageFiles(dir string) (map[string][]byte, error) {
	files := map[string][]byte{}
	if _, err := os.Stat(dir); err != nil {
		return nil, fmt.Errorf("stat package dir: %w", err)
	}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.Name() != "." && strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() || !isYAMLFile(path) {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read file %s: %w", rel, err)
		}
		files[filepath.ToSlash(rel)] = data
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walk package dir: %w", err)
	}
	return files, nil
}

func (v *validator) validateMetadata() {
	data, ok := v.files["metadata.yaml"]
	if !ok {
		v.addIssue("metadata.yaml", 0, "metadata.yaml is required")
		return
	}
	var meta packager.Metadata
	if err := yaml.Unmarshal(data, &meta); err != nil {
		v.addIssue("metadata.yaml", 0, fmt.Sprintf("parse metadata.yaml: %v", err))
		return
	}
	if err := meta.Validate(); err != nil {
		v.addIssue("metadata.yaml", 0, err.Error())
	}
}

func (v *validator) validateYAMLFiles() {
	paths := make([]string, 0, len(v.files))
	for path := range v.files {
		// Embedded Helm templates are source files, not rendered package manifests.
		if chart, _, ok := strings.Cut("/"+path, "/templates/"); ok {
			if _, hasChart := v.files[strings.TrimPrefix(chart+"/Chart.yaml", "/")]; hasChart {
				continue
			}
		}
		if isYAMLFile(path) {
			paths = append(paths, path)
		}
	}
	sort.Strings(paths)
	for _, path := range paths {
		v.result.Files++
		v.validateYAMLFile(path, v.files[path])
	}
}

func (v *validator) validateYAMLFile(path string, data []byte) {
	reader := utilyaml.NewYAMLReader(bufio.NewReader(bytes.NewReader(data)))
	for docIndex := 1; ; docIndex++ {
		docData, err := reader.Read()
		if err == io.EOF {
			return
		}
		if err != nil {
			v.addIssue(path, docIndex, fmt.Sprintf("read YAML document: %v", err))
			return
		}
		if len(bytes.TrimSpace(docData)) == 0 {
			continue
		}
		v.result.Documents++
		v.validateYAMLDocument(path, docIndex, docData)
	}
}

func (v *validator) validateYAMLDocument(path string, docIndex int, data []byte) {
	var meta metav1.TypeMeta
	if err := utilyaml.Unmarshal(data, &meta); err != nil {
		v.addIssue(path, docIndex, fmt.Sprintf("parse YAML: %v", err))
		return
	}

	switch meta.Kind {
	case "MiddlewareBaseline":
		var obj zeusv1.MiddlewareBaseline
		if err := utilyaml.Unmarshal(data, &obj); err != nil {
			v.addIssue(path, docIndex, fmt.Sprintf("decode MiddlewareBaseline: %v", err))
			return
		}
		v.recordDefinition(path, docIndex, meta, obj.Name)
		v.collectConfigurationValues(path, docIndex, obj.Spec.Configurations, obj.Spec.PreActions, obj.Spec.Necessary.Raw, obj.Spec.Parameters.Raw, nil)
	case "MiddlewareOperatorBaseline":
		var obj zeusv1.MiddlewareOperatorBaseline
		if err := utilyaml.Unmarshal(data, &obj); err != nil {
			v.addIssue(path, docIndex, fmt.Sprintf("decode MiddlewareOperatorBaseline: %v", err))
			return
		}
		v.recordDefinition(path, docIndex, meta, obj.Name)
		v.collectConfigurationValues(path, docIndex, obj.Spec.Configurations, obj.Spec.PreActions, nil, nil, obj.Spec.Globe)
	case "MiddlewareActionBaseline":
		var obj zeusv1.MiddlewareActionBaseline
		if err := utilyaml.Unmarshal(data, &obj); err != nil {
			v.addIssue(path, docIndex, fmt.Sprintf("decode MiddlewareActionBaseline: %v", err))
			return
		}
		v.recordDefinition(path, docIndex, meta, obj.Name)
		for _, step := range obj.Spec.Steps {
			if step.Type == "KubectlEdit" && cueConfigurations.MatchString(step.CUE) {
				v.configurationWriters[obj.Name] = append(v.configurationWriters[obj.Name], step.CUE)
			}
		}
	case "MiddlewareConfiguration":
		var obj zeusv1.MiddlewareConfiguration
		if err := utilyaml.Unmarshal(data, &obj); err != nil {
			v.addIssue(path, docIndex, fmt.Sprintf("decode MiddlewareConfiguration: %v", err))
			return
		}
		v.recordDefinition(path, docIndex, meta, obj.Name)
		v.configurations = append(v.configurations, configurationTemplate{
			path:     path,
			document: docIndex,
			name:     obj.Name,
			template: obj.Spec.Template,
		})
	}
}

func (v *validator) recordDefinition(path string, docIndex int, meta metav1.TypeMeta, name string) {
	dir, _, _ := strings.Cut(path, "/")
	if meta.APIVersion != zeusv1.GroupVersion.String() || name == "" || !definitionDirectoryMatches(dir, meta.Kind) {
		return
	}
	key := [2]string{meta.Kind, name}
	if first, exists := v.definitions[key]; exists {
		v.addIssue(path, docIndex, fmt.Sprintf("duplicate %s %q already declared in %s", meta.Kind, name, first.location()))
		return
	}
	v.definitions[key] = Issue{Path: path, Document: docIndex}
}

// OpenSaola installs four kinds of cluster-scoped package definitions.
// Plain CRDs and examples outside the publication directories have separate semantics.
func definitionDirectoryMatches(dir, kind string) bool {
	switch kind {
	case "MiddlewareBaseline", "MiddlewareOperatorBaseline":
		return dir == "baselines"
	case "MiddlewareActionBaseline":
		return dir == "actions"
	case "MiddlewareConfiguration":
		return dir == "configurations" || dir == "crds"
	default:
		return false
	}
}

// A baseline renders its parameters first, then uses them to render configuration values.
// Keep each reference separate: baselines can supply different types or feature settings.
func (v *validator) collectConfigurationValues(path string, index int, configs []zeusv1.Configuration, preActions []zeusv1.PreAction, rawNecessary, parameters []byte, globe *runtime.RawExtension) {
	form, err := necessary.Parse(rawNecessary)
	if err != nil {
		v.addIssue(path, index, err.Error())
		return
	}
	if len(configs) == 0 && form == nil {
		return
	}
	values := defaultTemplateValues()
	if form != nil {
		values.Necessary, err = form.Sample()
		if err != nil {
			v.addIssue(path, index, err.Error())
			return
		}
	} else if len(rawNecessary) != 0 {
		var fields map[string]any
		if err := json.Unmarshal(rawNecessary, &fields); err != nil {
			v.addIssue(path, index, fmt.Sprintf("decode necessary: %v", err))
			return
		}
		maps.Copy(values.Necessary, necessaryInputs(fields, ""))
	}
	if globe != nil && len(globe.Raw) > 0 {
		if err := json.Unmarshal(globe.Raw, &values.Globe); err != nil {
			v.addIssue(path, index, fmt.Sprintf("decode globe: %v", err))
			return
		}
	}
	if len(parameters) != 0 {
		if err := renderBaselineYAML(json.RawMessage(parameters), values, &values.Parameters); err != nil {
			v.addIssue(path, index, fmt.Sprintf("render parameters: %v", err))
			return
		}
	}
	var refs []zeusv1.Configuration
	if err := renderBaselineYAML(configs, values, &refs); err != nil {
		v.addIssue(path, index, fmt.Sprintf("render configuration references: %v", err))
		return
	}
	for _, ref := range refs {
		input := values
		input.Values = maps.Clone(values.Values)
		if len(ref.Values.Raw) > 0 {
			if err := json.Unmarshal(ref.Values.Raw, &input.Values); err != nil {
				v.addIssue(path, index, fmt.Sprintf("decode configuration %s values: %v", ref.Name, err))
				continue
			}
		}
		v.valuesByConfig[ref.Name] = append(v.valuesByConfig[ref.Name], baselineContext{source: path, values: input, preActions: preActions})
	}
}

// The operator treats a scalar containing just a Go expression as a YAML value.
// An extra pair of quotes inside the scalar explicitly keeps the result a string.
var quotedExpression = regexp.MustCompile(`(?m)(:[ \t]+)(?:'("?\{\{[^\n]*\}\}"?)'|"('?\{\{[^\n]*\}\}'?)")$`)

func renderBaselineYAML(source any, values templateValues, dst any) error {
	data, err := yaml.Marshal(source)
	if err != nil {
		return err
	}
	rendered, err := renderTemplate(string(quotedExpression.ReplaceAll(data, []byte("${1}${2}${3}"))), values)
	if err != nil {
		return err
	}
	return yaml.Unmarshal([]byte(rendered), dst)
}

// Such a PreAction can supply configuration values (e.g. a live Secret fingerprint)
// that are unavailable to an offline package build.
var cueConfigurations = regexp.MustCompile(`(?:\bconfigurations|"configurations")\s*:`)

func (v *validator) configurationWriter(input baselineContext, configName string) string {
	for _, action := range input.preActions {
		for _, cue := range v.configurationWriters[action.Name] {
			if strings.Contains(cue, strconv.Quote(configName)) {
				return action.Name
			}
		}
	}
	return ""
}

func (v *validator) validateConfigurationTemplates() {
	for _, cfg := range v.configurations {
		if strings.TrimSpace(cfg.template) == "" {
			v.addIssue(cfg.path, cfg.document, "MiddlewareConfiguration spec.template is required")
			continue
		}
		v.result.Templates++
		contexts := v.valuesByConfig[cfg.name]
		if len(contexts) == 0 {
			contexts = []baselineContext{{values: defaultTemplateValues()}}
		}
		for _, input := range contexts {
			rendered, err := renderTemplate(cfg.template, input.values)
			if err != nil {
				var missing *missingRequiredValue
				if input.source == "" && errors.As(err, &missing) {
					v.result.Deferred = append(v.result.Deferred, Issue{Path: cfg.path, Document: cfg.document, Message: "no baseline supplies this configuration's required input: " + missing.Error()})
					continue
				}
				if writer := v.configurationWriter(input, cfg.name); writer != "" && errors.As(err, &missing) {
					v.result.Deferred = append(v.result.Deferred, Issue{Path: cfg.path, Document: cfg.document,
						Message: fmt.Sprintf("%s: %s; check after PreAction %s supplies configuration values", input.source, missing, writer)})
					continue
				}
				message := fmt.Sprintf("render spec.template: %v", err)
				if input.source != "" {
					message += " (referenced by " + input.source + ")"
				}
				v.addIssue(cfg.path, cfg.document, message)
				continue
			}
			if strings.TrimSpace(rendered) == "" && !allowsConditionallyEmptyRender(cfg.template) {
				v.addIssue(cfg.path, cfg.document, "rendered spec.template is empty")
				continue
			}
			if strings.Contains(rendered, "<no value>") {
				if input.source != "" {
					v.addIssue(cfg.path, cfg.document, "rendered spec.template still contains <no value> (referenced by "+input.source+")")
					continue
				}
				v.result.Deferred = append(v.result.Deferred, Issue{Path: cfg.path, Document: cfg.document, Message: "no baseline supplies values for this configuration; verify with instance inputs"})
				rendered = strings.ReplaceAll(rendered, "<no value>", "saola-validate")
			}
			v.validateRenderedYAML(cfg.path, cfg.document, rendered)
		}
	}
}

func allowsConditionallyEmptyRender(templateText string) bool {
	trimmed := strings.TrimSpace(templateText)
	return strings.HasPrefix(trimmed, "{{ if ") ||
		strings.HasPrefix(trimmed, "{{- if ") ||
		strings.HasPrefix(trimmed, "{{if ") ||
		strings.HasPrefix(trimmed, "{{-if ")
}

func (v *validator) validateRenderedYAML(path string, docIndex int, rendered string) {
	reader := utilyaml.NewYAMLReader(bufio.NewReader(strings.NewReader(rendered)))
	for renderedDocIndex := 1; ; renderedDocIndex++ {
		docData, err := reader.Read()
		if err == io.EOF {
			return
		}
		if err != nil {
			v.addIssue(path, docIndex, fmt.Sprintf("read rendered YAML document %d: %v", renderedDocIndex, err))
			return
		}
		if len(bytes.TrimSpace(docData)) == 0 {
			continue
		}
		var doc map[string]any
		if err := utilyaml.Unmarshal(docData, &doc); err != nil {
			v.addIssue(path, docIndex, fmt.Sprintf("parse rendered YAML document %d: %v", renderedDocIndex, err))
			return
		}
		if err := validateRenderedObject(doc); err != nil {
			v.addIssue(path, docIndex, fmt.Sprintf("validate rendered YAML document %d: %v", renderedDocIndex, err))
			return
		}
	}
}

func validateRenderedObject(doc map[string]any) error {
	metadata, ok := doc["metadata"].(map[string]any)
	if !ok {
		return nil
	}
	for _, field := range []string{"labels", "annotations"} {
		value, exists := metadata[field]
		if !exists || value == nil {
			continue
		}
		if _, ok := value.(map[string]any); !ok {
			return fmt.Errorf("metadata.%s must be a map after rendering, got %T", field, value)
		}
	}
	return nil
}

func (v *validator) addIssue(path string, docIndex int, message string) {
	v.issues = append(v.issues, Issue{
		Path:     path,
		Document: docIndex,
		Message:  message,
	})
}

func isYAMLFile(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".yaml" || ext == ".yml"
}
