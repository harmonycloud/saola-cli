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

package create

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	zeusv1 "github.com/harmonycloud/opensaola/api/v1"
	"github.com/harmonycloud/saola-cli/internal/necessary"
)

func TestCollectFormValuesAndPreview(t *testing.T) {
	bl := &zeusv1.MiddlewareBaseline{}
	bl.Spec.Necessary.Raw = []byte(`{
        "schema":{"type":"object"},"uiSchema":{"ui:order":["mode","volumes","replicas","repository"]},
        "mode":{"schema":{"type":"string","oneOf":[{"title":"Deployment","const":"deploy"},{"title":"StatefulSet","const":"sts"}]}},
        "volumes":{"schema":{"type":"array","minItems":1,"maxItems":2,"items":{"type":"object","properties":{"size":{"type":"string"},"key":{"type":"string"}}}},
                   "uiSchema":{"items":{"ui:order":["size","key"],"key":{"ui:widget":"password"}}}},
        "replicas":{"schema":{"type":"integer","minimum":6,"multipleOf":2,"not":{"multipleOf":4}}},
        "repository":{"schema":{"type":"string"},"uiSchema":{"ui:widget":"hidden"}}
    }`)
	var paths []string
	data, shown, err := collectNecessary(t.Context(), nil, &baselineEntry{Baseline: bl}, func(f necessary.Field) (any, error) {
		paths = append(paths, strings.TrimPrefix(f.Path, "spec.necessary."))
		switch f.Type() {
		case "array":
			if _, err := parseField(f, "0"); err == nil {
				t.Fatal("invalid array count accepted")
			}
			return parseField(f, "2")
		case "integer":
			for _, bad := range []string{"4", "6.5", "8", "NaN", "null"} {
				if _, err := parseField(f, bad); err == nil {
					t.Fatalf("accepted %s", bad)
				}
			}
			return parseField(f, "10")
		}
		if opts := choices(f); len(opts) > 0 {
			if opts[1].label != "StatefulSet" {
				t.Fatal(opts)
			}
			return opts[1].value, nil
		}
		if f.Secret() {
			return parseField(f, "test-secret")
		}
		if f.UI["ui:widget"] == "hidden" {
			return parseField(f, "local.example/registry")
		}
		return parseField(f, "7Gi")
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(paths, []string{"mode", "volumes", "volumes[0].size", "volumes[0].key", "volumes[1].size", "volumes[1].key", "replicas", "repository"}) {
		t.Fatal(paths)
	}
	actual, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"mode":"sts","replicas":10,"repository":"local.example/registry","volumes":[{"key":"test-secret","size":"7Gi"},{"key":"test-secret","size":"7Gi"}]}`
	if string(actual) != want {
		t.Fatalf("submission %s", actual)
	}
	preview, err := json.Marshal(shown)
	if err != nil || string(preview) != strings.ReplaceAll(want, "test-secret", "******") {
		t.Fatalf("preview %s: %v", preview, err)
	}
}

func TestCollectFormChecksConditionalPassword(t *testing.T) {
	form, err := necessary.Parse([]byte(`{
        "schema":{"type":"object","if":{"properties":{"enable":{"const":true}}},"then":{"properties":{"password":{"minLength":8}}}},
        "uiSchema":{},"enable":{"schema":{"type":"boolean","default":false}},
        "password":{"schema":{"type":"string","default":""},"uiSchema":{"ui:widget":"password"}}
    }`))
	if err != nil {
		t.Fatal(err)
	}
	for _, enable := range []bool{false, true} {
		actual, _, err := form.Fill(func(f necessary.Field) (any, error) {
			if f.Type() == "boolean" {
				if enable {
					return choices(f)[1].value, nil
				}
				return choices(f)[0].value, nil
			}
			if enable {
				return parseField(f, "secret")
			}
			return parseField(f, "")
		})
		if enable {
			if err == nil || strings.Contains(err.Error(), "secret") || !strings.Contains(err.Error(), "password") {
				t.Fatalf("conditional failure: %v", err)
			}
		} else if err != nil || actual["enable"] != false || actual["password"] != "" {
			t.Fatalf("false and empty string: %v %v", actual, err)
		}
	}
}
