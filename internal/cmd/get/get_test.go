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

package get

import (
	"bytes"
	"reflect"

	zeusv1 "github.com/harmonycloud/opensaola/api/v1"
	"github.com/harmonycloud/saola-cli/internal/k8s"
	"github.com/harmonycloud/saola-cli/internal/printer"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/yaml"
	"testing"

	"github.com/harmonycloud/saola-cli/internal/config"
)

// TestNewCmdGet_HasSubcommands verifies that the "get" command registers all
// expected resource sub-commands.
//
// 验证 "get" 命令注册了所有预期的资源子命令。
func TestNewCmdGet_HasSubcommands(t *testing.T) {
	t.Parallel()
	cfg := &config.Config{}
	cmd := NewCmdGet(cfg)

	// Collect registered sub-command names.
	//
	// 收集已注册的子命令名称。
	subCmds := make(map[string]bool)
	for _, sub := range cmd.Commands() {
		subCmds[sub.Name()] = true
	}

	expected := []string{"middleware", "operator", "action", "baseline", "package", "all"}
	for _, name := range expected {
		if !subCmds[name] {
			t.Errorf("missing subcommand: %s", name)
		}
	}
}

// TestNewCmdGet_HasExample verifies that the "get" command provides Example text.
//
// 验证 "get" 命令提供了 Example 文本。
func TestNewCmdGet_HasExample(t *testing.T) {
	t.Parallel()
	cfg := &config.Config{}
	cmd := NewCmdGet(cfg)
	if cmd.Example == "" {
		t.Error("get command should have Example text")
	}
}

func TestManifestOutputPreservesAPIFields(t *testing.T) {
	scheme := runtime.NewScheme()
	for _, kind := range []string{"Middleware", "MiddlewareOperator", "MiddlewareAction"} {
		scheme.AddKnownTypeWithName(zeusv1.GroupVersion.WithKind(kind), &unstructured.Unstructured{})
		scheme.AddKnownTypeWithName(zeusv1.GroupVersion.WithKind(kind+"List"), &unstructured.UnstructuredList{})
	}
	manifest := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "middleware.cn/v1", "kind": "Middleware",
		"metadata": map[string]any{"name": "redis", "namespace": "prod"},
		"spec":     map[string]any{"reconcileOverrides": map[string]any{"name": "instance"}},
	}}
	// Keep the API object unstructured; the linked v0.1.2 Go type lacks reconcileOverrides.
	// 服务端包含超出 CLI 所依赖 Go 类型的字段。
	cli := fake.NewClientBuilder().WithScheme(scheme).WithObjects(manifest).Build()
	for _, fmt := range []string{"json", "yaml"} {
		p, err := printer.New(fmt)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"redis", ""} {
			var out bytes.Buffer
			got, err := k8s.ReadManifest(t.Context(), cli, "Middleware", "prod", name)
			if err != nil {
				t.Fatal(err)
			}
			if err := p.Print(&out, got); err != nil {
				t.Fatal(err)
			}
			var data map[string]any
			if err := yaml.Unmarshal(out.Bytes(), &data); err != nil {
				t.Fatal(err)
			}
			if name == "" {
				if data["kind"] != "MiddlewareList" {
					t.Fatalf("%s list kind: %v", fmt, data)
				}
				items, ok := data["items"].([]any)
				if !ok || len(items) != 1 {
					t.Fatalf("%s list items: %v", fmt, data)
				}
				data, ok = items[0].(map[string]any)
				if !ok {
					t.Fatalf("%s list item is %T, want an object", fmt, items[0])
				}
			}
			if data["kind"] != "Middleware" || data["apiVersion"] != "middleware.cn/v1" || !reflect.DeepEqual(data["spec"], manifest.Object["spec"]) {
				t.Fatalf("%s %q lost API fields: %v", fmt, name, data)
			}
		}
		for _, ns := range []string{"prod", "empty"} {
			var out bytes.Buffer
			if err := printManifestList(t.Context(), cli, p, &out, ns); err != nil {
				t.Fatal(err)
			}
			var data struct {
				APIVersion string
				Kind       string
				Items      []map[string]any
			}
			if err := yaml.Unmarshal(out.Bytes(), &data); err != nil {
				t.Fatal(err)
			}
			if data.APIVersion != "v1" || data.Kind != "List" || data.Items == nil {
				t.Fatalf("%s %s invalid list: %+v", fmt, ns, data)
			}
			if ns == "prod" && (len(data.Items) != 1 || !reflect.DeepEqual(data.Items[0]["spec"], manifest.Object["spec"])) {
				t.Fatalf("%s missing resource in aggregate: %+v", fmt, data)
			}
			if ns == "empty" && len(data.Items) != 0 {
				t.Fatalf("%s expected empty list: %+v", fmt, data)
			}
		}
	}
}
