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

package create

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	v1 "github.com/harmonycloud/opensaola/api/v1"
	"github.com/harmonycloud/saola-cli/internal/cmd/middleware"
	"github.com/harmonycloud/saola-cli/internal/cmd/operator"
	"github.com/harmonycloud/saola-cli/internal/config"
	"github.com/harmonycloud/saola-cli/internal/packager"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

func TestCreatePreflightWithoutCluster(t *testing.T) {
	const mid = "apiVersion: middleware.cn/v1\nkind: Middleware\nmetadata: {name: redis}\nspec: {baseline: redis}\n"
	for _, tc := range []struct {
		name, manifest string
		dryRun         bool
		wantErr        string
	}{
		{"interactive dry run", "", true, "--dry-run requires --file"},
		{"multiple manifests", mid + "---\n" + mid, false, "multiple resources"},
		{"multiple dry run", mid + "---\n" + mid, true, "multiple resources"},
		{"unsupported kind", strings.Replace(mid, "kind: Middleware", "kind: ConfigMap", 1), true, "unsupported resource kind"},
		{"wrong version", strings.Replace(mid, "middleware.cn/v1", "apps/v1", 1), true, "unsupported apiVersion"},
		{"no name", strings.Replace(mid, "{name: redis}", "{}", 1), true, "metadata.name"},
		{"legacy missing apiVersion", strings.Replace(mid, "apiVersion: middleware.cn/v1\n", "", 1), true, ""},
		{"invalid name", strings.Replace(mid, "{name: redis}", "{name: TYPO}", 1), true, "invalid metadata.name"},
		{"generated name", strings.Replace(mid, "{name: redis}", "{generateName: redis-}", 1), true, ""},
		{"invalid generated prefix alongside name", strings.Replace(mid, "{name: redis}", "{name: redis, generateName: TYPO}", 1), true, "invalid metadata.generateName"},
		{"comment only documents", "# comment\n---\n" + mid + "---\n# trailing comment\n", true, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := NewCmdCreate(&config.Config{Kubeconfig: filepath.Join(t.TempDir(), "missing")})
			var args []string
			if tc.manifest != "" {
				f := filepath.Join(t.TempDir(), "input.yaml")
				if err := os.WriteFile(f, []byte(tc.manifest), 0600); err != nil {
					t.Fatal(err)
				}
				args = append(args, "-f", f)
			}
			if tc.dryRun {
				args = append(args, "--dry-run")
			}
			cmd.SetArgs(args)
			err := cmd.Execute()
			if tc.wantErr == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("want %q, got %v", tc.wantErr, err)
			}
		})
	}
}

// Exercise both file entry points with the same multi-document package.
// 文件创建必须保留清单字段，且不能按包重复读取 Secret。
func TestCreateUsesListedPackageAndExplicitGVK(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "baselines"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "metadata.yaml"), []byte("name: demo\nversion: 1.0.0\napp: {version: [1.0.0]}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	data := `apiVersion: middleware.cn/v1
kind: MiddlewareBaseline
metadata: {name: first}
---
apiVersion: middleware.cn/v1
kind: MiddlewareBaseline
metadata: {name: second}
spec:
  operatorBaseline: {name: primary-op, gvkName: primary}
---
apiVersion: middleware.cn/v1
kind: MiddlewareOperatorBaseline
metadata: {name: primary-op}
`
	if err := os.WriteFile(filepath.Join(dir, "baselines", "all.yaml"), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	payload, meta, err := packager.PackDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{Namespace: "demo", PkgNamespace: "packages"}
	secret := packager.BuildInstallSecret("legacy", cfg.PkgNamespace, meta, payload)
	secret.Labels[v1.LabelEnabled] = "true"
	secret.Labels[v1.LabelProject] = "zeus-operator"
	disabled := secret.DeepCopy()
	disabled.Name = "disabled"
	disabled.Labels[v1.LabelEnabled] = "false"
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := v1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	lists, gets := 0, 0
	cli := fake.NewClientBuilder().WithScheme(scheme).WithObjects(secret, disabled).WithInterceptorFuncs(interceptor.Funcs{
		List: func(ctx context.Context, c client.WithWatch, items client.ObjectList, opts ...client.ListOption) error {
			if _, ok := items.(*corev1.SecretList); ok {
				lists++
			}
			return c.List(ctx, items, opts...)
		},
		Get: func(ctx context.Context, c client.WithWatch, k client.ObjectKey, o client.Object, opts ...client.GetOption) error {
			if _, ok := o.(*corev1.Secret); ok {
				gets++
			}
			return c.Get(ctx, k, o, opts...)
		},
	}).Build()
	mid := middleware.CreateOptions{Config: cfg, Client: cli, Manifest: []byte(`apiVersion: middleware.cn/v1
kind: Middleware
metadata: {name: demo}
spec:
  baseline: second
  operatorBaseline: {gvkName: secondary}
`)}
	if err := mid.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	key := client.ObjectKey{Name: "demo", Namespace: "demo"}
	var instance v1.Middleware
	if err := cli.Get(t.Context(), key, &instance); err != nil {
		t.Fatal(err)
	}
	if ref := instance.Spec.OperatorBaseline; ref.Name != "primary-op" || ref.GvkName != "secondary" || instance.Labels[v1.LabelPackageName] != "legacy" {
		t.Fatalf("unexpected operator reference %v, labels %v", ref, instance.Labels)
	}
	mo := operator.CreateOptions{Config: cfg, Client: cli, Manifest: []byte(`apiVersion: middleware.cn/v1
kind: MiddlewareOperator
metadata: {name: demo}
spec: {baseline: primary-op}
`)}
	if err := mo.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	var op v1.MiddlewareOperator
	if err := cli.Get(t.Context(), key, &op); err != nil {
		t.Fatal(err)
	}
	if op.Labels[v1.LabelPackageName] != "legacy" || op.Labels[v1.LabelPackageVersion] != "1.0.0" {
		t.Fatalf("unexpected operator labels %v", op.Labels)
	}
	if lists != 2 || gets != 0 {
		t.Fatalf("Secret requests for two creates: LIST=%d GET=%d", lists, gets)
	}
}
