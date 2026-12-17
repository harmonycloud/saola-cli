/*
Copyright 2026 The OpenSaola Authors.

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

package necessary

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestLegacyRequiresBothFormMarkers(t *testing.T) {
	for _, raw := range []string{"", "null", `{"schema":{"type":"object"},"version":"{}"}`, `{"schema":"{}","uiSchema":{}}`, `{"schema":{"type":"string"},"uiSchema":{}}`} {
		if form, err := Parse([]byte(raw)); err != nil || form != nil {
			t.Fatalf("legacy %q: form=%v, err=%v", raw, form, err)
		}
	}
}

func TestRejectMalformedForm(t *testing.T) {
	for _, tc := range []struct{ doc, want string }{
		{`{"schema":{"type":"object"},"uiSchema":{},"x":"{}"}`, "spec.necessary.x"},
		{`{"schema":{"type":"object","properties":{"x":{}}},"uiSchema":{},"x":{"schema":{}}}`, "duplicates"},
		{`{"schema":{"type":"object"},"uiSchema":{},"x":{"schema":{"type":"integer","minimum":"oops"}}}`, "spec.necessary.x.schema.minimum"},
		{`{"schema":{"type":"object"},"uiSchema":{},"x":{"schema":{"$ref":"https://example.invalid/schema"}}}`, "external schema references"},
	} {
		if _, err := Parse([]byte(tc.doc)); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("expected %q, got %v", tc.want, err)
		}
	}
}

func TestSampleUsesBusinessValues(t *testing.T) {
	form, err := Parse([]byte(`{
      "schema":{"type":"object","required":["uiOnly"]},"uiSchema":{},
      "repository":{"schema":{"type":"string"},"uiSchema":{"ui:widget":"hidden"}},
      "flag":{"schema":{"type":"boolean","default":false}},
      "password":{"schema":{"type":"string","default":""}},
      "service":{"schema":{"type":"object"},"port":{"schema":{"type":"integer","default":9007199254740993,"enum":[9007199254740993]}}},
      "volumes":{"schema":{"type":"array","minItems":2,"items":{"type":"object","properties":{
          "size":{"type":"string","pattern":"^[0-9]+Gi$"},"storageClass":{"type":"string","minLength":1}
      }}}}
    }`))
	if err != nil {
		t.Fatal(err)
	}
	values, err := form.Sample()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(values)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"flag":false,"password":"","repository":"registry.example.com","service":{"port":9007199254740993},"volumes":[{"size":"20Gi","storageClass":"standard"},{"size":"20Gi","storageClass":"standard"}]}`
	if string(raw) != want {
		t.Fatalf("got %s", raw)
	}
	values["volumes"] = []any{map[string]any{"size": "2Gi"}, map[string]any{"size": "4Gi", "storageClass": "standard"}}
	if err = Validate(form.Root, values, necessaryPath); err == nil || !strings.Contains(err.Error(), "storageClass") {
		t.Fatalf("missing item key: %v", err)
	}
	delete(values, "repository")
	delete(values, "volumes")
	if err = Validate(form.Root, values, necessaryPath); err == nil {
		t.Fatal("missing hidden property accepted")
	}
}

func TestSampleRejectsUnusableSchema(t *testing.T) {
	for _, field := range []string{
		`{"type":"integer","minimum":6,"default":4}`,
		`{"type":"array","minItems":1000000000,"items":{"type":"string"}}`,
		`{"type":"string","pattern":"^allowed$","default":"secret-value"}`,
	} {
		form, err := Parse([]byte(`{"schema":{"type":"object"},"uiSchema":{},"field":{"schema":` + field + `}}`))
		if err != nil {
			t.Fatal(err)
		}
		_, err = form.Sample()
		if err == nil || !strings.Contains(err.Error(), "spec.necessary.field") || strings.Contains(err.Error(), "secret-value") {
			t.Fatalf("unexpected error %v", err)
		}
	}
}
