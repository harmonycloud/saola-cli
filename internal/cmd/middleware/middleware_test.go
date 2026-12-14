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

package middleware

import (
	"context"
	"io"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	zeusv1 "github.com/harmonycloud/opensaola/api/v1"
	"github.com/harmonycloud/saola-cli/internal/cmdutil"
	"github.com/harmonycloud/saola-cli/internal/config"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	sigs "sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

// newScheme registers all types needed by the fake client.
//
// newScheme 注册 fake client 所需的所有类型。
func newScheme() *runtime.Scheme {
	s := runtime.NewScheme()
	_ = corev1.AddToScheme(s)
	_ = appsv1.AddToScheme(s)
	_ = zeusv1.AddToScheme(s)
	return s
}

// newFakeClient builds a fake controller-runtime client with the given seed objects.
//
// newFakeClient 使用给定的初始对象构建 fake controller-runtime 客户端。
func newFakeClient(objs ...sigs.Object) sigs.Client {
	return fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(objs...).Build()
}

// newCfg returns a minimal Config for tests.
//
// newCfg 返回测试用的最小 Config。
func newCfg(ns string) *config.Config {
	return &config.Config{Namespace: ns}
}

// writeTempYAML writes content to a temp file and returns its path.
// The caller is responsible for removing the file.
//
// writeTempYAML 将内容写入临时文件并返回路径，调用方负责删除。
func writeTempYAML(t *testing.T, content string) string {
	t.Helper()
	f, err := os.CreateTemp("", "mw-test-*.yaml")
	if err != nil {
		t.Fatalf("create temp file: %v", err)
	}
	if _, err = f.WriteString(content); err != nil {
		t.Fatalf("write temp file: %v", err)
	}
	_ = f.Close()
	return f.Name()
}

// ---------------------------------------------------------------------------
// create tests
// create 相关测试
// ---------------------------------------------------------------------------

// TestMiddlewareCreate_Success verifies that a valid manifest is created in the cluster.
//
// TestMiddlewareCreate_Success 验证合法 manifest 能在集群中成功创建。
func TestMiddlewareCreate_Success(t *testing.T) {
	yaml := `
apiVersion: middleware.cn/v1
kind: Middleware
metadata:
  name: my-redis
  namespace: staging
  labels:
    middleware.cn/packagename: redis-1.0.0
spec:
  baseline: redis-7
`
	path := writeTempYAML(t, yaml)
	defer func() {
		_ = os.Remove(path)
	}()

	o := &CreateOptions{
		Config: newCfg(""),
		File:   path,
		Client: newFakeClient(),
	}

	if err := o.Run(context.Background()); err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
}

// TestMiddlewareCreate_FileNotFound verifies that a missing file returns an error.
//
// TestMiddlewareCreate_FileNotFound 验证文件不存在时返回错误。
func TestMiddlewareCreate_FileNotFound(t *testing.T) {
	o := &CreateOptions{
		Config: newCfg("default"),
		File:   "/non/existent/path.yaml",
		Client: newFakeClient(),
	}

	err := o.Run(context.Background())
	if err == nil {
		t.Fatal("expected error for missing file, got nil")
	}
	if !strings.Contains(err.Error(), "read file") {
		t.Errorf("unexpected error message: %v", err)
	}
}

// TestMiddlewareCreate_InvalidYAML verifies that malformed YAML returns a parse error.
// Uses an unclosed bracket which is invalid in both YAML and JSON contexts.
//
// TestMiddlewareCreate_InvalidYAML 验证 YAML 格式错误时返回解析错误。
// 使用未闭合的括号，在 YAML 和 JSON 上下文中均无效。
func TestMiddlewareCreate_InvalidYAML(t *testing.T) {
	path := writeTempYAML(t, "key: [unclosed")
	defer func() {
		_ = os.Remove(path)
	}()

	o := &CreateOptions{
		Config: newCfg("default"),
		File:   path,
		Client: newFakeClient(),
	}

	err := o.Run(context.Background())
	if err == nil {
		t.Fatal("expected parse error, got nil")
	}
	if !strings.Contains(err.Error(), "parse middleware manifest") {
		t.Errorf("unexpected error message: %v", err)
	}
}

// TestMiddlewareCreate_NamespaceOverride verifies that --namespace overrides the manifest namespace.
//
// TestMiddlewareCreate_NamespaceOverride 验证 --namespace 覆盖 manifest 中的 namespace。
func TestMiddlewareCreate_NamespaceOverride(t *testing.T) {
	yaml := `
apiVersion: middleware.cn/v1
kind: Middleware
metadata:
  name: my-redis
  namespace: original-ns
  labels:
    middleware.cn/packagename: redis-1.0.0
spec:
  baseline: redis-7
`
	path := writeTempYAML(t, yaml)
	defer func() {
		_ = os.Remove(path)
	}()

	for _, tc := range []struct{ flag, want string }{
		{"override-ns", "override-ns"},
		{"", "original-ns"},
	} {
		cli := newFakeClient()
		o := &CreateOptions{Config: newCfg("env-ns"), File: path, Namespace: tc.flag, Client: cli}
		if err := o.Run(t.Context()); err != nil {
			t.Fatal(err)
		}
		if err := cli.Get(t.Context(), sigs.ObjectKey{Name: "my-redis", Namespace: tc.want}, &zeusv1.Middleware{}); err != nil {
			t.Errorf("namespace with flag %q: %v", tc.flag, err)
		}
	}
}

// TestMiddlewareCreate_DoesNotWarnWhenOperatorInstanceUsesBaseline verifies
// that operatorBaseline.name is matched against MiddlewareOperator.spec.baseline,
// rather than the MiddlewareOperator instance name.
//
// TestMiddlewareCreate_DoesNotWarnWhenOperatorInstanceUsesBaseline 验证
// operatorBaseline.name 应匹配 MiddlewareOperator.spec.baseline，而非实例名。
func TestMiddlewareCreate_DoesNotWarnWhenOperatorInstanceUsesBaseline(t *testing.T) {
	yaml := `
apiVersion: middleware.cn/v1
kind: Middleware
metadata:
  name: kong-route
  namespace: test-ns
  labels:
    middleware.cn/packagename: kong-2.2.3-1.0.0
spec:
  baseline: kong-httproute
  operatorBaseline:
    name: kong-operator-highly-available
    gvkName: HTTPRoute-v1
`
	path := writeTempYAML(t, yaml)
	defer func() {
		_ = os.Remove(path)
	}()

	operator := &zeusv1.MiddlewareOperator{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "kong-ha-operator",
			Namespace: "test-ns",
		},
		Spec: zeusv1.MiddlewareOperatorSpec{
			Baseline: "kong-operator-highly-available",
		},
	}
	o := &CreateOptions{
		Config: newCfg(""),
		File:   path,
		Client: newFakeClient(operator),
	}

	stderr, err := captureStderr(t, func() error {
		return o.Run(context.Background())
	})
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if stderr != "" {
		t.Fatalf("expected no missing-operator warning, got: %s", stderr)
	}
}

// TestMiddlewareCreate_WarnsWhenSameNamedOperatorUsesOtherBaseline verifies
// that a MiddlewareOperator with the baseline's name does not suppress the
// warning when its spec.baseline is different.
//
// TestMiddlewareCreate_WarnsWhenSameNamedOperatorUsesOtherBaseline 验证实例名
// 恰好等于基线名但 spec.baseline 不匹配时，不能错误地抑制告警。
func TestMiddlewareCreate_WarnsWhenSameNamedOperatorUsesOtherBaseline(t *testing.T) {
	yaml := `
apiVersion: middleware.cn/v1
kind: Middleware
metadata:
  name: kong-route
  namespace: test-ns
  labels:
    middleware.cn/packagename: kong-2.2.3-1.0.0
spec:
  baseline: kong-httproute
  operatorBaseline:
    name: kong-operator-highly-available
    gvkName: HTTPRoute-v1
`
	path := writeTempYAML(t, yaml)
	defer func() {
		_ = os.Remove(path)
	}()

	operator := &zeusv1.MiddlewareOperator{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "kong-operator-highly-available",
			Namespace: "test-ns",
		},
		Spec: zeusv1.MiddlewareOperatorSpec{
			Baseline: "other-operator-baseline",
		},
	}
	o := &CreateOptions{
		Config: newCfg(""),
		File:   path,
		Client: newFakeClient(operator),
	}

	stderr, err := captureStderr(t, func() error {
		return o.Run(context.Background())
	})
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if !strings.Contains(stderr, "saola create -f operator.yaml -n ") {
		t.Fatalf("expected a missing-operator warning with the create command, got %s", stderr)
	}
}

// ---------------------------------------------------------------------------
// delete tests
// delete 相关测试
// ---------------------------------------------------------------------------

// TestMiddlewareDelete_Success verifies that an existing object is deleted without error.
//
// TestMiddlewareDelete_Success 验证存在的对象能成功删除。
func TestMiddlewareDelete_Success(t *testing.T) {
	mw := &zeusv1.Middleware{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "my-redis",
			Namespace: "default",
		},
	}

	o := &DeleteOptions{
		Config:    newCfg("default"),
		Name:      "my-redis",
		Namespace: "default",
		Client:    newFakeClient(mw),
	}

	if err := o.Run(context.Background()); err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
}

// TestMiddlewareDelete_NotFound verifies that a missing object is handled silently (no error).
//
// TestMiddlewareDelete_NotFound 验证对象不存在时静默跳过，不返回错误。
func TestMiddlewareDelete_NotFound(t *testing.T) {
	o := &DeleteOptions{
		Config:    newCfg("default"),
		Name:      "ghost-redis",
		Namespace: "default",
		Client:    newFakeClient(),
	}

	if err := o.Run(context.Background()); err != nil {
		t.Fatalf("expected silent success for NotFound, got: %v", err)
	}
}

// TestMiddlewareDelete_NamespaceFromConfig verifies that Config.Namespace is used when --namespace is omitted.
//
// TestMiddlewareDelete_NamespaceFromConfig 验证未指定 --namespace 时使用 Config.Namespace。
func TestMiddlewareDelete_NamespaceFromConfig(t *testing.T) {
	mw := &zeusv1.Middleware{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "my-redis",
			Namespace: "from-config",
		},
	}

	o := &DeleteOptions{
		Config: newCfg("from-config"),
		Name:   "my-redis",
		// Namespace is intentionally empty; should fall back to Config.Namespace.
		//
		// Namespace 故意留空，应回退到 Config.Namespace。
		Client: newFakeClient(mw),
	}

	if err := o.Run(context.Background()); err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
}

// ---------------------------------------------------------------------------
// get tests
// get 相关测试
// ---------------------------------------------------------------------------

// TestMiddlewareGet_Single verifies that a named object is fetched and printed.
//
// TestMiddlewareGet_Single 验证按名称获取单个对象并输出。
func TestMiddlewareGet_Single(t *testing.T) {
	mw := &zeusv1.Middleware{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "my-redis",
			Namespace: "default",
		},
		Spec: zeusv1.MiddlewareSpec{Baseline: "redis-7"},
	}

	o := &GetOptions{
		Config:    newCfg("default"),
		Name:      "my-redis",
		Namespace: "default",
		Output:    "table",
		Client:    newFakeClient(mw),
	}

	if err := o.Run(context.Background()); err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
}

// TestMiddlewareGet_List verifies that all objects in a namespace are listed.
//
// TestMiddlewareGet_List 验证列出 namespace 内所有对象。
func TestMiddlewareGet_List(t *testing.T) {
	mw1 := &zeusv1.Middleware{
		ObjectMeta: metav1.ObjectMeta{Name: "redis-1", Namespace: "default"},
	}
	mw2 := &zeusv1.Middleware{
		ObjectMeta: metav1.ObjectMeta{Name: "redis-2", Namespace: "default"},
	}

	o := &GetOptions{
		Config:    newCfg("default"),
		Output:    "table",
		Namespace: "default",
		Client:    newFakeClient(mw1, mw2),
	}

	if err := o.Run(context.Background()); err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
}

// TestMiddlewareGet_NotFound verifies that querying a missing object returns an error.
//
// TestMiddlewareGet_NotFound 验证查询不存在的对象时返回错误。
func TestMiddlewareGet_NotFound(t *testing.T) {
	o := &GetOptions{
		Config:    newCfg("default"),
		Name:      "ghost",
		Namespace: "default",
		Output:    "table",
		Client:    newFakeClient(),
	}

	err := o.Run(context.Background())
	if err == nil {
		t.Fatal("expected error for missing object, got nil")
	}
	if !strings.Contains(err.Error(), "get middleware") {
		t.Errorf("unexpected error message: %v", err)
	}
}

// TestMiddlewareGet_AllNamespaces verifies that --all-namespaces lists across all namespaces.
//
// TestMiddlewareGet_AllNamespaces 验证 --all-namespaces 能跨命名空间列出所有对象。
func TestMiddlewareGet_AllNamespaces(t *testing.T) {
	mw1 := &zeusv1.Middleware{
		ObjectMeta: metav1.ObjectMeta{Name: "redis-a", Namespace: "ns-a"},
	}
	mw2 := &zeusv1.Middleware{
		ObjectMeta: metav1.ObjectMeta{Name: "redis-b", Namespace: "ns-b"},
	}

	o := &GetOptions{
		Config:        newCfg(""),
		Output:        "table",
		AllNamespaces: true,
		Client:        newFakeClient(mw1, mw2),
	}

	if err := o.Run(context.Background()); err != nil {
		t.Fatalf("expected no error with --all-namespaces, got: %v", err)
	}
}

// ---------------------------------------------------------------------------
// describe tests
// describe 相关测试
// ---------------------------------------------------------------------------

// TestMiddlewareDescribe_Success verifies that a found object is printed in human-readable form.
//
// TestMiddlewareDescribe_Success 验证存在的对象能以可读格式输出。
func TestMiddlewareDescribe_Success(t *testing.T) {
	mw := &zeusv1.Middleware{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "my-redis",
			Namespace: "default",
			Labels:    map[string]string{"env": "test"},
		},
		Spec: zeusv1.MiddlewareSpec{Baseline: "redis-7"},
		Status: zeusv1.MiddlewareStatus{
			State: "Running",
		},
	}

	o := &DescribeOptions{
		Config:    newCfg("default"),
		Name:      "my-redis",
		Namespace: "default",
		Client:    newFakeClient(mw),
	}

	if err := o.Run(context.Background()); err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
}

// TestMiddlewareDescribe_NotFound verifies that describing a missing object returns an error.
//
// TestMiddlewareDescribe_NotFound 验证对象不存在时返回错误。
func TestMiddlewareDescribe_NotFound(t *testing.T) {
	o := &DescribeOptions{
		Config:    newCfg("default"),
		Name:      "ghost",
		Namespace: "default",
		Client:    newFakeClient(),
	}

	err := o.Run(context.Background())
	if err == nil {
		t.Fatal("expected error for missing object, got nil")
	}
	if !strings.Contains(err.Error(), "get middleware") {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestMiddlewareDescribe_PrintsFullFieldPathDiagnostic(t *testing.T) {
	diagnostic := "phase=config-validation; resource=middleware.cn/v1/Middleware middleware/demo-milvus; fieldPath=spec.necessary.resource.etcd.volume; expected=present; actual=missing; generation=7; observedGeneration=6; staleStatus=true"
	mw := &zeusv1.Middleware{
		ObjectMeta: metav1.ObjectMeta{
			Name:       "demo-milvus",
			Namespace:  "middleware",
			Generation: 7,
		},
		Spec: zeusv1.MiddlewareSpec{Baseline: "milvus"},
		Status: zeusv1.MiddlewareStatus{
			ObservedGeneration: 6,
			Reason:             diagnostic,
			CustomResources: zeusv1.CustomResources{
				Phase:  zeusv1.PhaseFailed,
				Reason: diagnostic,
			},
			Conditions: []metav1.Condition{{
				Type:    "Checked",
				Status:  metav1.ConditionFalse,
				Reason:  "MissingRequiredField",
				Message: diagnostic,
			}},
		},
	}
	o := &DescribeOptions{
		Config:    newCfg("middleware"),
		Name:      "demo-milvus",
		Namespace: "middleware",
		Client:    newFakeClient(mw),
	}

	got, err := captureStdout(func() error {
		return o.Run(context.Background())
	})
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	for _, want := range []string{
		"Name:",
		"demo-milvus",
		"Namespace:",
		"middleware",
		"ObservedGeneration:",
		"6",
		"Phase:",
		"Failed",
		"Diagnostics:",
		"fieldPath=spec.necessary.resource.etcd.volume",
		"expected=present",
		"actual=missing",
		"generation=7",
		"observedGeneration=6",
		"staleStatus=true",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("expected middleware describe output to contain %q, got %q", want, got)
		}
	}
}

func captureStdout(run func() error) (string, error) {
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		return "", err
	}
	os.Stdout = w
	runErr := run()
	_ = w.Close()
	os.Stdout = old
	out, readErr := io.ReadAll(r)
	if readErr != nil {
		return "", readErr
	}
	if runErr != nil {
		return string(out), runErr
	}
	return string(out), nil
}

func captureStderr(t *testing.T, run func() error) (string, error) {
	t.Helper()
	old := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		return "", err
	}
	os.Stderr = w
	defer func() {
		os.Stderr = old
		_ = r.Close()
	}()

	runErr := run()
	if err := w.Close(); err != nil {
		return "", err
	}
	out, err := io.ReadAll(r)
	if err != nil {
		return "", err
	}
	return string(out), runErr
}

// ---------------------------------------------------------------------------
// upgrade tests
// upgrade 相关测试
// ---------------------------------------------------------------------------

// TestMiddlewareUpgrade_Success verifies that an existing Middleware is patched
// with upgrade annotations when --to-version is supplied.
//
// TestMiddlewareUpgrade_Success 验证存在的 Middleware 在指定 --to-version 时
// 能被成功打上升级 annotation。
func TestMiddlewareUpgrade_Success(t *testing.T) {
	mw := &zeusv1.Middleware{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "my-redis",
			Namespace: "default",
		},
		Spec: zeusv1.MiddlewareSpec{Baseline: "redis-7"},
	}

	o := &UpgradeOptions{
		Config:    newCfg("default"),
		Name:      "my-redis",
		Namespace: "default",
		ToVersion: "7.2.1",
		Client:    newFakeClient(mw),
	}

	if err := o.Run(context.Background()); err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
}

// TestMiddlewareUpgrade_NotFound verifies that upgrading a non-existent
// Middleware returns an error.
//
// TestMiddlewareUpgrade_NotFound 验证对不存在的 Middleware 执行升级时返回错误。
func TestMiddlewareUpgrade_NotFound(t *testing.T) {
	o := &UpgradeOptions{
		Config:    newCfg("default"),
		Name:      "ghost-redis",
		Namespace: "default",
		ToVersion: "7.2.1",
		Client:    newFakeClient(),
	}

	err := o.Run(context.Background())
	if err == nil {
		t.Fatal("expected error for missing middleware, got nil")
	}
	if !strings.Contains(err.Error(), "get middleware") {
		t.Errorf("unexpected error message: %v", err)
	}
}

// TestMiddlewareUpgrade_AlreadyInProgress verifies that triggering an upgrade
// while another upgrade is pending returns an error.
//
// TestMiddlewareUpgrade_AlreadyInProgress 验证在已有升级进行中时再次触发升级会返回错误。
func TestMiddlewareUpgrade_AlreadyInProgress(t *testing.T) {
	mw := &zeusv1.Middleware{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "my-redis",
			Namespace: "default",
			Annotations: map[string]string{
				zeusv1.LabelUpdate: "6.0.0",
			},
		},
		Spec: zeusv1.MiddlewareSpec{Baseline: "redis-7"},
	}

	o := &UpgradeOptions{
		Config:    newCfg("default"),
		Name:      "my-redis",
		Namespace: "default",
		ToVersion: "7.2.1",
		Client:    newFakeClient(mw),
	}

	err := o.Run(context.Background())
	if err == nil {
		t.Fatal("expected error for in-progress upgrade, got nil")
	}
	if !strings.Contains(err.Error(), "upgrade already in progress") {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestInstanceCommandsUseContextNamespace(t *testing.T) {
	kubeconfig := writeTempYAML(t, `apiVersion: v1
kind: Config
clusters:
- name: local
  cluster: {server: "https://example.invalid"}
contexts:
- name: current
  context: {cluster: local, namespace: team-a}
current-context: current
`)
	t.Cleanup(func() { _ = os.Remove(kubeconfig) })
	cfg := &config.Config{Kubeconfig: kubeconfig}
	defaultInstance := &zeusv1.Middleware{ObjectMeta: metav1.ObjectMeta{Name: "redis", Namespace: "default"}}
	cli := newFakeClient(defaultInstance)
	manifest := writeTempYAML(t, `apiVersion: middleware.cn/v1
kind: Middleware
metadata: {name: redis, labels: {middleware.cn/packagename: redis}}
spec: {baseline: test}
`)
	t.Cleanup(func() { _ = os.Remove(manifest) })
	if err := (&CreateOptions{Config: cfg, File: manifest, Client: cli}).Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	out, err := captureStdout(func() error {
		return (&DescribeOptions{Config: cfg, Name: "redis", Client: cli}).Run(t.Context())
	})
	if err != nil || !strings.Contains(out, "team-a") {
		t.Fatalf("describe output %q, error %v", out, err)
	}
	if err := (&UpgradeOptions{Config: cfg, Name: "redis", ToVersion: "v2", Client: cli}).Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	instance := &zeusv1.Middleware{}
	key := sigs.ObjectKey{Name: "redis", Namespace: "team-a"}
	if err := cli.Get(t.Context(), key, instance); err != nil || instance.Annotations[zeusv1.LabelUpdate] != "v2" {
		t.Fatalf("context instance upgrade annotations %v, error %v", instance.Annotations, err)
	}
	if err := (&DeleteOptions{Config: cfg, Name: "redis", Client: cli}).Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := cli.Get(t.Context(), key, instance); !apierrors.IsNotFound(err) {
		t.Fatalf("context instance still exists: %v", err)
	}
	if err := cli.Get(t.Context(), sigs.ObjectKeyFromObject(defaultInstance), instance); err != nil || instance.Annotations[zeusv1.LabelUpdate] != "" {
		t.Fatalf("unexpected change to default instance: %v, error %v", instance.Annotations, err)
	}
}

func TestWaitForUpgradeReportsTerminalFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		mw := &zeusv1.Middleware{ObjectMeta: metav1.ObjectMeta{Name: "redis", Namespace: "test"}}
		mw.Status.State = zeusv1.StateUnavailable
		mw.Status.Reason = "target package install failed"
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		err := cmdutil.WaitForUpgrade(ctx, newFakeClient(mw), mw, cmdutil.UpgradeTarget{Version: "v2"})
		if err == nil || !strings.Contains(err.Error(), "upgrade failed: target package install failed") || ctx.Err() != nil {
			t.Fatalf("expected terminal failure before timeout, got %v", err)
		}
	})
}
