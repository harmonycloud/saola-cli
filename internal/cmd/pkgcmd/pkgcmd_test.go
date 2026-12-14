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

package pkgcmd

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	zeusv1 "github.com/harmonycloud/opensaola/api/v1"
	"github.com/harmonycloud/saola-cli/internal/config"
	saolaconsts "github.com/harmonycloud/saola-cli/internal/consts"
	"github.com/harmonycloud/saola-cli/internal/packager"
	"github.com/harmonycloud/saola-cli/internal/packages"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime"
	sigs "sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

// newScheme builds a runtime.Scheme with all types needed by fake client tests.
//
// newScheme 构建包含测试所需全部类型的 runtime.Scheme。
func newScheme() *runtime.Scheme {
	s := runtime.NewScheme()
	_ = corev1.AddToScheme(s)
	_ = appsv1.AddToScheme(s)
	_ = metav1.AddMetaToScheme(s)
	_ = zeusv1.AddToScheme(s)
	return s
}

// newFakeClient returns a fake controller-runtime client using the shared scheme.
//
// newFakeClient 返回使用共享 scheme 的 fake controller-runtime 客户端。
func newFakeClient(objs ...runtime.Object) sigs.Client {
	scheme := newScheme()
	clientObjs := make([]sigs.Object, 0, len(objs))
	for _, o := range objs {
		if co, ok := o.(sigs.Object); ok {
			clientObjs = append(clientObjs, co)
		}
	}
	return fake.NewClientBuilder().WithScheme(scheme).WithObjects(clientObjs...).Build()
}

func newMetadataClient(objs ...*metav1.PartialObjectMetadata) sigs.Client {
	return &metadataClient{objects: objs}
}

// makePkgDir creates a minimal valid package directory for tests.
// The directory contains only metadata.yaml with name and version fields.
//
// makePkgDir 为测试创建最小合法包目录，目录内只有含 name 和 version 字段的 metadata.yaml。
func makePkgDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	_ = os.WriteFile(
		filepath.Join(dir, "metadata.yaml"),
		[]byte("name: testpkg\nversion: \"1.0.0\"\n"),
		0o644,
	)
	return dir
}

// testConfig returns a minimal *config.Config suitable for unit tests.
//
// testConfig 返回适合单元测试的最小 *config.Config。
func testConfig() *config.Config {
	return &config.Config{
		PkgNamespace: "test-ns",
	}
}

// buildPackedSecret packs dir and returns a Secret ready to pre-load into fake client.
//
// buildPackedSecret 打包 dir 并返回可预加载到 fake client 的 Secret。
func buildPackedSecret(t *testing.T, dir, ns string) *corev1.Secret {
	t.Helper()
	data, meta, err := packager.PackDir(dir)
	if err != nil {
		t.Fatalf("packager.PackDir: %v", err)
	}
	secret := packager.BuildInstallSecret("", ns, meta, data)
	return secret
}

func metadataForSecret(secret *corev1.Secret) *metav1.PartialObjectMetadata {
	obj := &metav1.PartialObjectMetadata{
		ObjectMeta: metav1.ObjectMeta{
			Name:              secret.Name,
			Namespace:         secret.Namespace,
			Labels:            secret.Labels,
			Annotations:       secret.Annotations,
			CreationTimestamp: secret.CreationTimestamp,
		},
	}
	obj.SetGroupVersionKind(corev1.SchemeGroupVersion.WithKind("Secret"))
	return obj
}

type metadataClient struct {
	sigs.Client
	objects []*metav1.PartialObjectMetadata
}

func (c *metadataClient) Get(_ context.Context, key sigs.ObjectKey, obj sigs.Object, _ ...sigs.GetOption) error {
	target, ok := obj.(*metav1.PartialObjectMetadata)
	if !ok {
		return fmt.Errorf("unexpected get object type %T", obj)
	}
	for _, item := range c.objects {
		if item.Name == key.Name && item.Namespace == key.Namespace {
			*target = *item.DeepCopy()
			return nil
		}
	}
	return fmt.Errorf("metadata object %s/%s not found", key.Namespace, key.Name)
}

func (c *metadataClient) List(_ context.Context, list sigs.ObjectList, opts ...sigs.ListOption) error {
	target, ok := list.(*metav1.PartialObjectMetadataList)
	if !ok {
		return fmt.Errorf("unexpected list object type %T", list)
	}
	listOpts := &sigs.ListOptions{}
	for _, opt := range opts {
		opt.ApplyToList(listOpts)
	}
	for _, item := range c.objects {
		if listOpts.Namespace != "" && item.Namespace != listOpts.Namespace {
			continue
		}
		if listOpts.LabelSelector != nil && !listOpts.LabelSelector.Matches(labels.Set(item.Labels)) {
			continue
		}
		target.Items = append(target.Items, *item.DeepCopy())
	}
	return nil
}

// ─────────────────────────────────────────────
// install tests
// ─────────────────────────────────────────────

// TestInstall_DryRun verifies that a dry-run prints the manifest and returns nil without hitting k8s.
//
// TestInstall_DryRun 验证 dry-run 时打印 Secret 清单并返回 nil，不调用 k8s。
func TestInstall_DryRun(t *testing.T) {
	dir := makePkgDir(t)
	o := &InstallOptions{
		Config: testConfig(),
		PkgDir: dir,
		DryRun: true,
		// No Client — any real k8s call would panic / error; DryRun exits before that.
		// 不注入 Client，DryRun 应在 k8s 调用之前返回，不会触发 panic。
	}
	if err := o.Run(context.Background()); err != nil {
		t.Fatalf("expected nil error, got: %v", err)
	}
}

// TestInstall_Success verifies that a valid package dir creates the Secret via fake client.
//
// TestInstall_Success 验证合法包目录通过 fake client 成功创建 Secret。
func TestInstall_Success(t *testing.T) {
	dir := makePkgDir(t)
	cli := newFakeClient()
	o := &InstallOptions{
		Config: testConfig(),
		PkgDir: dir,
		Client: cli,
	}
	if err := o.Run(context.Background()); err != nil {
		t.Fatalf("expected nil error, got: %v", err)
	}

	// Verify the Secret was created in the fake cluster.
	// 验证 Secret 已在 fake 集群中创建。
	secret := &corev1.Secret{}
	key := sigs.ObjectKey{Name: "testpkg-1.0.0", Namespace: "test-ns"}
	if err := cli.Get(context.Background(), key, secret); err != nil {
		t.Fatalf("Secret not found after install: %v", err)
	}
}

// TestInstall_DoesNotRunPackageValidation verifies install only packs and uploads
// the directory. Package validation remains available through "saola validate".
//
// TestInstall_DoesNotRunPackageValidation 验证 install 只打包并上传目录；
// 包校验由 "saola validate" 单独承担。
func TestInstall_DoesNotRunPackageValidation(t *testing.T) {
	dir := makePkgDir(t)
	configDir := filepath.Join(dir, "configurations")
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		t.Fatalf("mkdir configurations: %v", err)
	}
	if err := os.WriteFile(
		filepath.Join(configDir, "broken.yaml"),
		[]byte("apiVersion: middleware.cn/v1\nkind: MiddlewareConfiguration\nmetadata:\n  name: broken\nspec:\n  template: |\n    apiVersion: v1\n    kind: ConfigMap\n    metadata\n      name: broken\n"),
		0o644,
	); err != nil {
		t.Fatalf("write invalid package file: %v", err)
	}

	cli := newFakeClient()
	o := &InstallOptions{
		Config: testConfig(),
		PkgDir: dir,
		Client: cli,
	}
	if err := o.Run(context.Background()); err != nil {
		t.Fatalf("expected install to upload without package validation, got: %v", err)
	}

	secret := &corev1.Secret{}
	key := sigs.ObjectKey{Name: "testpkg-1.0.0", Namespace: "test-ns"}
	if err := cli.Get(context.Background(), key, secret); err != nil {
		t.Fatalf("Secret not found after install: %v", err)
	}
}

// TestInstall_AlreadyExists verifies that installing over an existing Secret returns an error.
//
// TestInstall_AlreadyExists 验证对已存在 Secret 安装时返回 "already exists" 错误。
func TestInstall_AlreadyExists(t *testing.T) {
	dir := makePkgDir(t)
	existing := buildPackedSecret(t, dir, "test-ns")
	cli := newFakeClient(existing)

	o := &InstallOptions{
		Config: testConfig(),
		PkgDir: dir,
		Client: cli,
	}
	err := o.Run(context.Background())
	if err == nil {
		t.Fatal("expected error for already-existing Secret, got nil")
	}
	if !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("expected 'already exists' in error, got: %v", err)
	}
}

// TestInstall_InvalidDir verifies that a directory without metadata.yaml returns an error.
//
// TestInstall_InvalidDir 验证不含 metadata.yaml 的目录返回错误。
func TestInstall_InvalidDir(t *testing.T) {
	dir := t.TempDir() // No metadata.yaml.  // 没有 metadata.yaml。
	o := &InstallOptions{
		Config: testConfig(),
		PkgDir: dir,
		Client: newFakeClient(),
	}
	if err := o.Run(context.Background()); err == nil {
		t.Fatal("expected error for invalid pkg dir, got nil")
	}
}

// ─────────────────────────────────────────────
// uninstall tests
// ─────────────────────────────────────────────

// TestUninstall_Success verifies that an existing Secret gets the package cleanup
// finalizer and a delete request.
//
// TestUninstall_Success 验证对已存在 Secret 成功添加清理 finalizer 并发起删除。
func TestUninstall_Success(t *testing.T) {
	ns := "test-ns"
	secret := &corev1.Secret{
		Data: map[string][]byte{saolaconsts.Release: []byte("packed release")},
		ObjectMeta: metav1.ObjectMeta{
			Name:      "redis-v1",
			Namespace: ns,
			Labels: map[string]string{
				zeusv1.LabelProject: saolaconsts.ProjectOpenSaola,
			},
		},
	}
	cli := newFakeClient(secret)

	o := &UninstallOptions{
		Config: &config.Config{PkgNamespace: ns},
		Name:   "redis-v1",
		Client: cli,
	}
	if err := o.Run(context.Background()); err != nil {
		t.Fatalf("expected nil error, got: %v", err)
	}

	// Verify the finalizer was patched before the delete request.
	// 验证删除请求前已打上 finalizer。
	got := &corev1.Secret{}
	if err := cli.Get(context.Background(), sigs.ObjectKey{Name: "redis-v1", Namespace: ns}, got); err != nil {
		t.Fatalf("get Secret after uninstall: %v", err)
	}
	if !hasString(got.Finalizers, finalizerPackageSecret) {
		t.Fatalf("expected package cleanup finalizer, got %#v", got.Finalizers)
	}
	if got.GetDeletionTimestamp() == nil {
		t.Fatalf("expected Secret to be pending deletion")
	}
}

func TestUninstall_BlocksWhenPackageIsUsed(t *testing.T) {
	ns := "test-ns"
	secret := &corev1.Secret{
		Data: map[string][]byte{saolaconsts.Release: []byte("packed release")},
		ObjectMeta: metav1.ObjectMeta{
			Name:      "redis-v1",
			Namespace: ns,
			Labels: map[string]string{
				zeusv1.LabelProject: saolaconsts.ProjectOpenSaola,
			},
		},
	}
	middleware := &zeusv1.Middleware{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "my-redis",
			Namespace: "app",
			Labels: map[string]string{
				zeusv1.LabelPackageName: "redis-v1",
			},
		},
		Spec: zeusv1.MiddlewareSpec{Baseline: "redis-cluster"},
	}
	cli := newFakeClient(secret, middleware)

	o := &UninstallOptions{
		Config: &config.Config{PkgNamespace: ns},
		Name:   "redis-v1",
		Client: cli,
	}
	err := o.Run(context.Background())
	if err == nil {
		t.Fatal("expected package usage error, got nil")
	}
	if !strings.Contains(err.Error(), "saola delete middleware my-redis -n app") {
		t.Fatalf("expected delete hint in error, got: %v", err)
	}

	got := &corev1.Secret{}
	if getErr := cli.Get(context.Background(), sigs.ObjectKey{Name: "redis-v1", Namespace: ns}, got); getErr != nil {
		t.Fatalf("get Secret after failed uninstall: %v", getErr)
	}
	if got.Annotations[zeusv1.LabelUnInstall] == "true" {
		t.Fatalf("uninstall annotation should not be patched when package is in use")
	}
	if hasString(got.Finalizers, finalizerPackageSecret) {
		t.Fatalf("finalizer should not be patched when package is in use")
	}
}

func TestDisable_Success(t *testing.T) {
	ns := "test-ns"
	secret := &corev1.Secret{
		Data: map[string][]byte{saolaconsts.Release: []byte("packed release")},
		ObjectMeta: metav1.ObjectMeta{
			Name:      "redis-v1",
			Namespace: ns,
			Labels: map[string]string{
				zeusv1.LabelProject: saolaconsts.ProjectOpenSaola,
				zeusv1.LabelEnabled: "true",
			},
		},
	}
	mp := &zeusv1.MiddlewarePackage{
		ObjectMeta: metav1.ObjectMeta{
			Name: "redis-v1",
			Labels: map[string]string{
				zeusv1.LabelEnabled: "true",
			},
		},
	}
	cli := newFakeClient(secret, mp)

	o := &DisableOptions{
		Config: &config.Config{PkgNamespace: ns},
		Name:   "redis-v1",
		Client: cli,
	}
	if err := o.Run(context.Background()); err != nil {
		t.Fatalf("expected nil error, got: %v", err)
	}

	gotSecret := &corev1.Secret{}
	if err := cli.Get(context.Background(), sigs.ObjectKey{Name: "redis-v1", Namespace: ns}, gotSecret); err != nil {
		t.Fatalf("get Secret after disable: %v", err)
	}
	if gotSecret.Labels[zeusv1.LabelEnabled] != "false" {
		t.Fatalf("expected Secret enabled=false, got %q", gotSecret.Labels[zeusv1.LabelEnabled])
	}

	gotMP := &zeusv1.MiddlewarePackage{}
	if err := cli.Get(context.Background(), sigs.ObjectKey{Name: "redis-v1"}, gotMP); err != nil {
		t.Fatalf("get MiddlewarePackage after disable: %v", err)
	}
	if gotMP.Labels[zeusv1.LabelEnabled] != "false" {
		t.Fatalf("expected MiddlewarePackage enabled=false, got %q", gotMP.Labels[zeusv1.LabelEnabled])
	}
}

// TestUninstall_NotFound verifies that uninstalling a missing Secret returns a not-found error.
//
// TestUninstall_NotFound 验证卸载不存在的 Secret 时返回 not found 错误。
func TestUninstall_NotFound(t *testing.T) {
	o := &UninstallOptions{
		Config: testConfig(),
		Name:   "missing-pkg",
		Client: newFakeClient(),
	}
	err := o.Run(context.Background())
	if err == nil {
		t.Fatal("expected error for missing Secret, got nil")
	}
	if !strings.Contains(err.Error(), "not found") {
		t.Fatalf("expected 'not found' in error, got: %v", err)
	}
}

// ─────────────────────────────────────────────
// upgrade tests
// ─────────────────────────────────────────────

// TestUpgrade_NewSecret verifies that upgrade creates a new Secret when none exists.
//
// TestUpgrade_NewSecret 验证不存在旧 Secret 时 upgrade 成功创建新 Secret。
func TestUpgrade_NewSecret(t *testing.T) {
	dir := makePkgDir(t)
	cli := newFakeClient()

	o := &UpgradeOptions{
		Config: testConfig(),
		PkgDir: dir,
		Client: cli,
	}
	if err := o.Run(context.Background()); err != nil {
		t.Fatalf("expected nil error, got: %v", err)
	}

	secret := &corev1.Secret{}
	key := sigs.ObjectKey{Name: "testpkg-1.0.0", Namespace: "test-ns"}
	if err := cli.Get(context.Background(), key, secret); err != nil {
		t.Fatalf("Secret not found after upgrade: %v", err)
	}
}

func TestUpgrade_ReusesExistingPackageSecret(t *testing.T) {
	for _, state := range []string{"enabled", "installing", "disabled"} {
		t.Run(state, func(t *testing.T) {
			dir := makePkgDir(t)
			original := buildPackedSecret(t, dir, "test-ns")
			original.UID = "original-package"
			original.Finalizers = []string{"keep-package"}
			if state != "installing" {
				original.Annotations = nil
			}
			if state == "enabled" {
				original.Labels[zeusv1.LabelEnabled] = "true"
			}
			// The same source files in a fresh checkout have different TAR timestamps.
			if err := os.Chtimes(filepath.Join(dir, "metadata.yaml"), time.Unix(42, 0), time.Unix(42, 0)); err != nil {
				t.Fatal(err)
			}
			cli := newFakeClient(original)
			o := &UpgradeOptions{Config: testConfig(), PkgDir: dir, Client: cli}
			if err := o.Run(context.Background()); err != nil {
				t.Fatal(err)
			}
			stored := &corev1.Secret{}
			if err := cli.Get(context.Background(), sigs.ObjectKeyFromObject(original), stored); err != nil {
				t.Fatal(err)
			}
			if stored.UID != original.UID || stored.DeletionTimestamp != nil || !reflect.DeepEqual(stored.Data, original.Data) || !reflect.DeepEqual(stored.Finalizers, original.Finalizers) {
				t.Fatal("upgrade replaced or deleted the original package")
			}
			_, pending := stored.Annotations[zeusv1.LabelInstall]
			if pending != (state != "enabled") {
				t.Errorf("install request = %v for %s", pending, state)
			}
		})
	}
}

func TestUpgrade_LeavesConflictingSecretsIntact(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*corev1.Secret)
		want   string
	}{
		{"changed-content", func(*corev1.Secret) {}, "bump version"},
		{"unrelated-secret", func(s *corev1.Secret) { s.Labels = nil }, "belongs to another resource"},
		{"unrelated-component", func(s *corev1.Secret) { s.Labels[zeusv1.LabelComponent] = "other" }, "different package"},
		{"pending-uninstall", func(s *corev1.Secret) { s.Annotations[zeusv1.LabelUnInstall] = "true" }, "pending uninstall"},
		{"failed", func(s *corev1.Secret) { s.Annotations[zeusv1.AnnotationInstallError] = "invalid baseline" }, "invalid baseline"},
		{"terminating", func(s *corev1.Secret) { now := metav1.Now(); s.DeletionTimestamp = &now }, "being deleted"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := makePkgDir(t)
			original := buildPackedSecret(t, dir, "test-ns")
			original.Name = "custom-name"
			original.Labels[zeusv1.LabelPackageName] = original.Name
			original.UID = "original-package"
			original.Finalizers = []string{"keep-package"}
			tc.mutate(original)
			cli := newFakeClient(original)
			if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("updated"), 0o644); err != nil {
				t.Fatal(err)
			}
			stored := &corev1.Secret{}
			key := sigs.ObjectKeyFromObject(original)
			if err := cli.Get(context.Background(), key, stored); err != nil {
				t.Fatal(err)
			}
			before := stored.DeepCopy()
			o := &UpgradeOptions{Config: testConfig(), PkgDir: dir, Name: original.Name, Client: cli}
			if err := o.Run(context.Background()); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected %q, got %v", tc.want, err)
			}
			if err := cli.Get(context.Background(), key, stored); err != nil || !reflect.DeepEqual(before, stored) {
				t.Fatalf("upgrade modified original Secret: %v", err)
			}
		})
	}
}

// TestUpgrade_InvalidDir verifies that an invalid package directory returns an error before k8s calls.
//
// TestUpgrade_InvalidDir 验证无效包目录在调用 k8s 之前返回错误。
func TestUpgrade_InvalidDir(t *testing.T) {
	dir := t.TempDir()
	o := &UpgradeOptions{
		Config: testConfig(),
		PkgDir: dir,
		Client: newFakeClient(),
	}
	if err := o.Run(context.Background()); err == nil {
		t.Fatal("expected error for invalid pkg dir, got nil")
	}
}

// ─────────────────────────────────────────────
// build tests
// ─────────────────────────────────────────────

// TestBuild_Success verifies that a valid package directory produces a .pkg output file.
//
// TestBuild_Success 验证合法包目录生成 .pkg 输出文件。
func TestBuild_Success(t *testing.T) {
	dir := makePkgDir(t)
	outDir := t.TempDir()
	outPath := filepath.Join(outDir, "testpkg-1.0.0.pkg")

	o := &BuildOptions{
		Config: testConfig(),
		PkgDir: dir,
		Output: outPath,
	}
	if err := o.Run(); err != nil {
		t.Fatalf("expected nil error, got: %v", err)
	}

	// Verify the output file exists and is non-empty.
	// 验证输出文件存在且非空。
	info, err := os.Stat(outPath)
	if err != nil {
		t.Fatalf("output file not found: %v", err)
	}
	if info.Size() == 0 {
		t.Fatal("output file is empty")
	}
}

// TestBuild_DefaultOutputName verifies that omitting --output generates <name>-<version>.pkg in cwd.
//
// TestBuild_DefaultOutputName 验证不指定 --output 时在当前目录生成 <name>-<version>.pkg。
func TestBuild_DefaultOutputName(t *testing.T) {
	dir := makePkgDir(t)

	// Change working directory to a temp dir so the default output file lands there.
	// 切换工作目录到临时目录，确保默认输出文件落在可控路径。
	tmpCwd := t.TempDir()
	orig, _ := os.Getwd()
	if err := os.Chdir(tmpCwd); err != nil {
		t.Skipf("cannot chdir: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(orig) })

	o := &BuildOptions{
		Config: testConfig(),
		PkgDir: dir,
		Output: "", // Let Run() pick the default name.  // 让 Run() 使用默认命名。
	}
	if err := o.Run(); err != nil {
		t.Fatalf("expected nil error, got: %v", err)
	}

	expected := filepath.Join(tmpCwd, "testpkg-1.0.0.pkg")
	if _, err := os.Stat(expected); err != nil {
		t.Fatalf("expected output file %s not found: %v", expected, err)
	}
}

func TestBuild_RepeatInsidePackage(t *testing.T) {
	dir := makePkgDir(t)
	t.Chdir(dir)
	if err := os.WriteFile("older.pkg", []byte("previous build"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, output := range []string{"", "dist/custom.archive"} {
		path := output
		if path == "" {
			path = "testpkg-1.0.0.pkg"
		}
		var previous []byte
		for i := 0; i < 3; i++ {
			o := &BuildOptions{Config: testConfig(), PkgDir: ".", Output: output}
			if err := o.Run(); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if i > 0 && !bytes.Equal(got, previous) {
				t.Fatalf("build %d changed output for %q", i, path)
			}
			files, err := packages.ReadArchiveFiles(got)
			if err != nil || len(files) != 1 || len(files["metadata.yaml"]) == 0 {
				t.Fatalf("unexpected archive entries or read error: count=%d err=%v", len(files), err)
			}
			previous = got
		}
	}
}

// TestBuild_InvalidDir verifies that a directory without metadata.yaml returns an error.
//
// TestBuild_InvalidDir 验证不含 metadata.yaml 的目录返回错误。
func TestBuild_InvalidDir(t *testing.T) {
	dir := t.TempDir()
	o := &BuildOptions{
		Config: testConfig(),
		PkgDir: dir,
	}
	if err := o.Run(); err == nil {
		t.Fatal("expected error for invalid pkg dir, got nil")
	}
}

func TestValidate_Success(t *testing.T) {
	dir := makePkgDir(t)
	o := &ValidateOptions{
		Config: testConfig(),
		PkgDir: dir,
		Output: "table",
	}
	if err := o.Run(); err != nil {
		t.Fatalf("expected nil error, got: %v", err)
	}
}

func TestValidate_InvalidTemplate(t *testing.T) {
	dir := makePkgDir(t)
	configDir := filepath.Join(dir, "configurations")
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		t.Fatalf("mkdir configurations: %v", err)
	}
	if err := os.WriteFile(filepath.Join(configDir, "bad.yaml"), []byte(`apiVersion: middleware.cn/v1
kind: MiddlewareConfiguration
metadata:
  name: bad-config
spec:
  template: |
    apiVersion: v1
    kind: ConfigMap
    metadata:
      name: "{{ .Globe.Name }}"
      labels: {{ .Globe.Labels }}
`), 0o644); err != nil {
		t.Fatalf("write invalid configuration: %v", err)
	}

	o := &ValidateOptions{
		Config: testConfig(),
		PkgDir: dir,
		Output: "table",
	}
	if err := o.Run(); err == nil {
		t.Fatal("expected validation error for invalid rendered template")
	}
}

// ─────────────────────────────────────────────
// inspect tests
// ─────────────────────────────────────────────

// TestInspect_Success verifies that a valid packed Secret in the fake cluster is described without error.
//
// TestInspect_Success 验证 fake 集群中存在有效打包 Secret 时 inspect 不返回错误。
func TestInspect_Success(t *testing.T) {
	ns := "test-ns"
	dir := makePkgDir(t)
	secret := buildPackedSecret(t, dir, ns)

	cli := newFakeClient(secret)
	o := &InspectOptions{
		Config: &config.Config{PkgNamespace: ns},
		Name:   secret.Name,
		Output: "table",
		Client: cli,
	}
	if err := o.Run(context.Background()); err != nil {
		t.Fatalf("expected nil error, got: %v", err)
	}
}

// TestInspect_NotFound verifies that inspecting a missing package returns an error.
//
// TestInspect_NotFound 验证查询不存在的包时返回错误。
func TestInspect_NotFound(t *testing.T) {
	o := &InspectOptions{
		Config: testConfig(),
		Name:   "no-such-pkg",
		Output: "table",
		Client: newFakeClient(),
	}
	if err := o.Run(context.Background()); err == nil {
		t.Fatal("expected error for missing package, got nil")
	}
}

// ─────────────────────────────────────────────
// list tests
// ─────────────────────────────────────────────

// TestList_Empty verifies that listing when no packages exist prints a "No packages found." message.
//
// TestList_Empty 验证没有包时 list 打印 "No packages found." 并返回 nil。
func TestList_Empty(t *testing.T) {
	o := &ListOptions{
		Config: testConfig(),
		Output: "table",
		Client: newFakeClient(),
	}
	if err := o.Run(context.Background()); err != nil {
		t.Fatalf("expected nil error, got: %v", err)
	}
}

// TestList_WithPackage verifies that a pre-existing package Secret appears in the list.
//
// TestList_WithPackage 验证预置包 Secret 可以被 list 正确列出。
func TestList_WithPackage(t *testing.T) {
	ns := "test-ns"
	dir := makePkgDir(t)
	secret := buildPackedSecret(t, dir, ns)

	cli := newMetadataClient(metadataForSecret(secret))
	o := &ListOptions{
		Config: &config.Config{PkgNamespace: ns},
		Output: "table",
		Client: cli,
	}
	if err := o.Run(context.Background()); err != nil {
		t.Fatalf("expected nil error, got: %v", err)
	}
}

// TestList_FilterByComponent verifies that --component filter returns matching packages only.
//
// TestList_FilterByComponent 验证 --component 过滤后只返回匹配的包。
func TestList_FilterByComponent(t *testing.T) {
	ns := "test-ns"
	dir := makePkgDir(t)
	secret := buildPackedSecret(t, dir, ns)

	cli := newMetadataClient(metadataForSecret(secret))
	o := &ListOptions{
		Config:    &config.Config{PkgNamespace: ns},
		Output:    "table",
		Component: "testpkg",
		Client:    cli,
	}
	if err := o.Run(context.Background()); err != nil {
		t.Fatalf("expected nil error, got: %v", err)
	}
}

// TestGet_WithPackage verifies that lightweight get reads package metadata.
//
// TestGet_WithPackage 验证轻量 get 可以读取包元数据。
func TestGet_WithPackage(t *testing.T) {
	ns := "test-ns"
	dir := makePkgDir(t)
	secret := buildPackedSecret(t, dir, ns)

	cli := newMetadataClient(metadataForSecret(secret))
	o := &GetOptions{
		Config: &config.Config{PkgNamespace: ns},
		Name:   secret.Name,
		Output: "table",
		Client: cli,
	}
	if err := o.Run(context.Background()); err != nil {
		t.Fatalf("expected nil error, got: %v", err)
	}
}

func TestPackageMutationsRejectUnrelatedSecret(t *testing.T) {
	for _, project := range []string{"", saolaconsts.ProjectOpenSaola} {
		original := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "registry", Namespace: "test-ns", Labels: map[string]string{zeusv1.LabelProject: project}}, Data: map[string][]byte{"ordinary": []byte("fixture")}}
		cli := newFakeClient(original)
		ctx := context.Background()
		for _, op := range []func(context.Context) error{
			(&DisableOptions{Config: testConfig(), Name: original.Name, Client: cli}).Run,
			(&UninstallOptions{Config: testConfig(), Name: original.Name, Client: cli}).Run,
		} {
			if err := op(ctx); err == nil || !strings.Contains(err.Error(), "not an OpenSaola package Secret") {
				t.Fatalf("mutation returned %v", err)
			}
			got := &corev1.Secret{}
			if err := cli.Get(ctx, sigs.ObjectKeyFromObject(original), got); err != nil || got.DeletionTimestamp != nil || len(got.Finalizers) != 0 || !reflect.DeepEqual(got.Labels, original.Labels) {
				t.Fatalf("non-package Secret changed: %v", err)
			}
		}
	}
}

func TestPackageVersionNameIsSharedByInstallAndUpgrade(t *testing.T) {
	dir := makePkgDir(t)
	cli := newFakeClient()
	ctx := context.Background()
	if err := (&InstallOptions{Config: testConfig(), PkgDir: dir, Client: cli, Name: "first"}).Run(ctx); err != nil {
		t.Fatal(err)
	}
	for _, publish := range []func(context.Context) error{
		(&InstallOptions{Config: testConfig(), PkgDir: dir, Client: cli}).Run,
		(&UpgradeOptions{Config: testConfig(), PkgDir: dir, Client: cli, Name: "third"}).Run,
	} {
		if err := publish(ctx); err == nil || !strings.Contains(err.Error(), "first") {
			t.Fatalf("expected existing name in conflict message, got %v", err)
		}
	}
	secrets := &corev1.SecretList{}
	if err := cli.List(ctx, secrets); err != nil || len(secrets.Items) != 1 || secrets.Items[0].Name != "first" {
		t.Fatalf("unexpected published packages: count=%d err=%v", len(secrets.Items), err)
	}
}

func TestResumeInterruptedPackagePublication(t *testing.T) {
	dir := makePkgDir(t)
	pending := buildPackedSecret(t, dir, "test-ns")
	pending.Labels[zeusv1.LabelProject] = stagedProject
	pending.Annotations = nil
	pending.UID = "original"
	cli := newFakeClient(pending)
	if err := (&InstallOptions{Config: testConfig(), PkgDir: dir, Client: cli}).Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := &corev1.Secret{}
	if err := cli.Get(context.Background(), sigs.ObjectKeyFromObject(pending), got); err != nil || got.UID != pending.UID || got.Labels[zeusv1.LabelProject] != saolaconsts.ProjectOpenSaola || got.Annotations[zeusv1.LabelInstall] != "true" {
		t.Fatalf("expected original Secret with install request: %v", err)
	}
}

func TestConcurrentVersionCandidatesPublishOnlyOnce(t *testing.T) {
	ctx := t.Context()
	dir := makePkgDir(t)
	var contenders []*corev1.Secret
	cli := newFakeClient()
	for _, name := range []string{"aaa", "bbb"} {
		s := buildPackedSecret(t, dir, "test-ns")
		s.Name = name
		s.Labels[zeusv1.LabelPackageName] = name
		s.Labels[zeusv1.LabelProject] = stagedProject
		s.Annotations = nil
		if err := cli.Create(ctx, s); err != nil {
			t.Fatal(err)
		}
		contenders = append(contenders, s)
	}
	done := make(chan error, len(contenders))
	for _, s := range contenders {
		go func() { done <- publishStagedPackage(ctx, cli, s) }()
	}
	var successes int
	for range contenders {
		if err := <-done; err == nil {
			successes++
		} else if !strings.Contains(err.Error(), "aaa") {
			t.Fatal(err)
		}
	}
	items := &corev1.SecretList{}
	if err := cli.List(ctx, items); err != nil {
		t.Fatal(err)
	}
	if successes != 1 || len(items.Items) != 1 || items.Items[0].Name != "aaa" || items.Items[0].Labels[zeusv1.LabelProject] != saolaconsts.ProjectOpenSaola {
		t.Fatalf("successful publications=%d remaining secrets=%d", successes, len(items.Items))
	}
}
