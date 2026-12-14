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

// Package packages provides package Secret parsing and baseline discovery
// for saola-cli. This is a local mirror of opensaola/internal/service/packages
// which saola-cli can no longer import after the pkg/ -> internal/ migration.
//
// packages 包提供包 Secret 的解析和 baseline 发现功能。
// 这是 opensaola/internal/service/packages 的本地镜像，
// 在 pkg/ -> internal/ 迁移后 saola-cli 无法再导入原包。
package packages

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"path"
	"sort"
	"strings"
	"time"

	zeusv1 "github.com/harmonycloud/opensaola/api/v1"
	saolaconsts "github.com/harmonycloud/saola-cli/internal/consts"
	k8shelper "github.com/harmonycloud/saola-cli/internal/k8s"
	"github.com/harmonycloud/saola-cli/internal/tarutil"
	"github.com/klauspost/compress/zstd"
	corev1 "k8s.io/api/core/v1"
	apiErrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/yaml"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// Release is the Secret data key for the zstd-compressed package TAR.
// Must stay in sync with opensaola/internal/service/packages.Release.
//
// Release 是 Secret data 中 zstd 压缩包 TAR 的 key，
// 必须与 opensaola/internal/service/packages.Release 保持一致。
const Release = saolaconsts.Release

var (
	// DataNamespace is the namespace where package Secrets live.
	//
	// DataNamespace 是包 Secret 所在的命名空间。
	DataNamespace = "default"
)

// SetDataNamespace sets the namespace used for all subsequent package lookups.
//
// SetDataNamespace 设置后续所有包查找使用的命名空间。
func SetDataNamespace(namespace string) {
	DataNamespace = namespace
}

// Metadata mirrors opensaola/internal/service/packages.Metadata.
// Field layout must stay in sync.
//
// Metadata 镜像自 opensaola/internal/service/packages.Metadata。
// 字段布局必须保持一致。
type Metadata struct {
	Name        string `json:"name"`
	Version     string `json:"version"`
	App         App    `json:"app"`
	Owner       string `json:"owner"`
	Type        string `json:"type"`
	Description string `json:"description"`
}

// App holds version information for the middleware application.
//
// App 保存中间件应用的版本信息。
type App struct {
	Version           []string `json:"version"`
	DeprecatedVersion []string `json:"deprecatedVersion"`
}

// Package mirrors opensaola/internal/service/packages.Package.
//
// Package 镜像自 opensaola/internal/service/packages.Package。
type Package struct {
	Name      string            `json:"name"`
	Created   string            `json:"created"`
	Files     map[string][]byte `json:"file"`
	Component string            `json:"component"`
	Metadata  *Metadata         `json:"metadata"`
	Enabled   bool              `json:"enabled"`
}

// Option mirrors opensaola/internal/service/packages.Option.
//
// Option 镜像自 opensaola/internal/service/packages.Option。
type Option struct {
	LabelComponent      string
	LabelPackageVersion string
}

// ---------------------------------------------------------------------------
// Core operations
// 核心操作
// ---------------------------------------------------------------------------

// Restrict both metadata and payload reads to package Secrets on the API server.
// 在 API 服务端按新旧项目标签过滤，避免读取其他 Secret。
func packageSelector(match map[string]string) (client.MatchingLabelsSelector, error) {
	selector, err := metav1.LabelSelectorAsSelector(&metav1.LabelSelector{
		MatchLabels: match,
		MatchExpressions: []metav1.LabelSelectorRequirement{{
			Key: zeusv1.LabelProject, Operator: metav1.LabelSelectorOpIn,
			Values: []string{saolaconsts.ProjectOpenSaola, saolaconsts.ProjectLegacy},
		}},
	})
	return client.MatchingLabelsSelector{Selector: selector}, err
}

// ListEnabledSecrets returns package data and labels from a single snapshot.
// 创建时一次读取已启用包的内容和标签，同名基线优先沿用当前项目。
func ListEnabledSecrets(ctx context.Context, cli client.Client, namespace string) (*corev1.SecretList, error) {
	selector, err := packageSelector(map[string]string{zeusv1.LabelEnabled: "true"})
	if err != nil {
		return nil, err
	}
	secrets, err := k8shelper.GetSecrets(ctx, cli, namespace, selector)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(secrets.Items, func(i, j int) bool {
		return secrets.Items[i].Labels[zeusv1.LabelProject] == saolaconsts.ProjectOpenSaola &&
			secrets.Items[j].Labels[zeusv1.LabelProject] == saolaconsts.ProjectLegacy
	})
	return secrets, nil
}

// List reads middleware packages matching the given option filters.
//
// List 读取符合筛选条件的中间件包列表。
func List(ctx context.Context, cli client.Client, opt Option) ([]*Package, error) {
	lbs := make(map[string]string)
	if opt.LabelComponent != "" {
		lbs[zeusv1.LabelComponent] = opt.LabelComponent
	}
	if opt.LabelPackageVersion != "" {
		lbs[zeusv1.LabelPackageVersion] = opt.LabelPackageVersion
	}
	selector, err := packageSelector(lbs)
	if err != nil {
		return nil, err
	}
	secrets, err := k8shelper.GetSecretMetadatas(ctx, cli, DataNamespace, selector)
	if err != nil {
		return nil, err
	}

	pkgs := make([]*Package, 0, len(secrets.Items))
	for idx := range secrets.Items {
		pkgs = append(pkgs, packageFromSecretMetadata(&secrets.Items[idx]))
	}
	return pkgs, nil
}

// GetSummary retrieves only package Secret metadata by name.
//
// GetSummary 根据名称仅获取包 Secret 的元数据。
func GetSummary(ctx context.Context, cli client.Client, name string) (*Package, error) {
	s, err := k8shelper.GetSecretMetadata(ctx, cli, name, DataNamespace)
	if err != nil {
		return nil, fmt.Errorf("get secret metadata failed: %w", err)
	}
	if !saolaconsts.IsPackageProject(s.Labels[zeusv1.LabelProject]) {
		return nil, fmt.Errorf("Secret %q is not an OpenSaola package Secret", s.Name)
	}
	return packageFromSecretMetadata(s), nil
}

// Get retrieves and parses a single package Secret by name.
//
// Get 根据名称获取并解析单个包 Secret。
func Get(ctx context.Context, cli client.Client, name string) (*Package, error) {
	s, err := k8shelper.GetSecret(ctx, cli, name, DataNamespace)
	if err != nil {
		return nil, fmt.Errorf("get secret failed: %w", err)
	}
	return parseSecret(s)
}

// GetMetadata retrieves metadata from a package Secret.
//
// GetMetadata 从包 Secret 中获取元数据。
func GetMetadata(ctx context.Context, cli client.Client, packageName string) (*Metadata, error) {
	pkg, err := Get(ctx, cli, packageName)
	if err != nil {
		return nil, err
	}

	return pkg.Metadata, nil
}

// ---------------------------------------------------------------------------
// Baseline discovery
// Baseline 发现
// ---------------------------------------------------------------------------

// readBaselines follows the installation order and checks the type per document.
// 按安装目录、文件名和文档顺序逐条识别基线，避免注释和模板中的 kind 误匹配。
func readBaselines[T any](pkg *Package, kind string) ([]*T, error) {
	dir := "baselines/"
	if kind == "MiddlewareActionBaseline" {
		dir = "actions/"
	}
	var paths []string
	for filename := range pkg.Files {
		ext := strings.ToLower(path.Ext(filename))
		if strings.HasPrefix(filename, dir) && (ext == ".yaml" || ext == ".yml") {
			paths = append(paths, filename)
		}
	}
	sort.Strings(paths)
	results := make([]*T, 0)
	seen := map[string]string{}
	for _, filename := range paths {
		reader := yaml.NewYAMLReader(bufio.NewReader(bytes.NewReader(pkg.Files[filename])))
		for doc := 1; ; doc++ {
			data, err := reader.Read()
			if err == io.EOF {
				break
			}
			where := fmt.Sprintf("%s#%d", filename, doc)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", where, err)
			}
			raw, err := yaml.ToJSON(data)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", where, err)
			}
			var header struct {
				metav1.TypeMeta
				Metadata struct{ Name string }
			}
			if err = json.Unmarshal(raw, &header); err != nil {
				return nil, fmt.Errorf("%s: %w", where, err)
			}
			if header.APIVersion != zeusv1.GroupVersion.String() || header.Kind != kind {
				continue
			}
			name := header.Metadata.Name
			if name == "" {
				return nil, fmt.Errorf("%s: %s requires metadata.name", where, kind)
			}
			if first, ok := seen[name]; ok {
				return nil, fmt.Errorf("%s: duplicate %s %q already declared in %s", where, kind, name, first)
			}
			seen[name] = where
			item := new(T)
			if err = json.Unmarshal(raw, item); err != nil {
				return nil, fmt.Errorf("%s: %w", where, err)
			}
			results = append(results, item)
		}
	}
	return results, nil
}

// MiddlewareBaselinesFromSecret also supplies the app versions for interactive creation.
// 交互创建直接复用同一包中的应用版本信息。
func MiddlewareBaselinesFromSecret(secret *corev1.Secret) ([]*zeusv1.MiddlewareBaseline, *Metadata, error) {
	pkg, err := parseSecret(secret)
	if err != nil {
		return nil, nil, err
	}
	items, err := readBaselines[zeusv1.MiddlewareBaseline](pkg, "MiddlewareBaseline")
	return items, pkg.Metadata, err
}

// OperatorBaselinesFromSecret reads operator baselines without a second GET.
// 复用列表数据读取 Operator 基线。
func OperatorBaselinesFromSecret(secret *corev1.Secret) ([]*zeusv1.MiddlewareOperatorBaseline, error) {
	pkg, err := parseSecret(secret)
	if err != nil {
		return nil, err
	}
	return readBaselines[zeusv1.MiddlewareOperatorBaseline](pkg, "MiddlewareOperatorBaseline")
}

// GetMiddlewareBaselines returns all MiddlewareBaseline definitions from a package.
//
// GetMiddlewareBaselines 返回包中所有的 MiddlewareBaseline 定义。
func GetMiddlewareBaselines(ctx context.Context, cli client.Client, packageName string) ([]*zeusv1.MiddlewareBaseline, error) {
	pkg, err := Get(ctx, cli, packageName)
	if err != nil {
		return nil, err
	}

	return readBaselines[zeusv1.MiddlewareBaseline](pkg, "MiddlewareBaseline")
}

// GetMiddlewareBaseline returns a single MiddlewareBaseline by name from a package.
//
// GetMiddlewareBaseline 从包中返回指定名称的单个 MiddlewareBaseline。
func GetMiddlewareBaseline(ctx context.Context, cli client.Client, name, packageName string) (*zeusv1.MiddlewareBaseline, error) {
	items, err := GetMiddlewareBaselines(ctx, cli, packageName)
	if err != nil {
		return nil, err
	}
	for _, b := range items {
		if b.Name == name {
			return b, nil
		}
	}
	return nil, apiErrors.NewNotFound(schema.GroupResource{Group: zeusv1.GroupVersion.Group, Resource: "MiddlewareBaseline"}, name)
}

// GetMiddlewareOperatorBaselines returns all MiddlewareOperatorBaseline definitions from a package.
//
// GetMiddlewareOperatorBaselines 返回包中所有的 MiddlewareOperatorBaseline 定义。
func GetMiddlewareOperatorBaselines(ctx context.Context, cli client.Client, packageName string) ([]*zeusv1.MiddlewareOperatorBaseline, error) {
	pkg, err := Get(ctx, cli, packageName)
	if err != nil {
		return nil, err
	}

	return readBaselines[zeusv1.MiddlewareOperatorBaseline](pkg, "MiddlewareOperatorBaseline")
}

// GetMiddlewareOperatorBaseline returns a single MiddlewareOperatorBaseline by name from a package.
//
// GetMiddlewareOperatorBaseline 从包中返回指定名称的单个 MiddlewareOperatorBaseline。
func GetMiddlewareOperatorBaseline(ctx context.Context, cli client.Client, name, packageName string) (*zeusv1.MiddlewareOperatorBaseline, error) {
	items, err := GetMiddlewareOperatorBaselines(ctx, cli, packageName)
	if err != nil {
		return nil, err
	}
	for _, b := range items {
		if b.Name == name {
			return b, nil
		}
	}
	return nil, apiErrors.NewNotFound(schema.GroupResource{Group: zeusv1.GroupVersion.Group, Resource: "MiddlewareOperatorBaseline"}, name)
}

// GetMiddlewareActionBaselines returns all MiddlewareActionBaseline definitions from a package.
//
// GetMiddlewareActionBaselines 返回包中所有的 MiddlewareActionBaseline 定义。
func GetMiddlewareActionBaselines(ctx context.Context, cli client.Client, packageName string) ([]*zeusv1.MiddlewareActionBaseline, error) {
	pkg, err := Get(ctx, cli, packageName)
	if err != nil {
		return nil, err
	}

	return readBaselines[zeusv1.MiddlewareActionBaseline](pkg, "MiddlewareActionBaseline")
}

// ---------------------------------------------------------------------------
// Compression
// 压缩 / 解压
// ---------------------------------------------------------------------------

// Compress applies zstd compression to data.
//
// Compress 对数据进行 zstd 压缩。
func Compress(data []byte) ([]byte, int, error) {
	buf := bytes.NewBuffer([]byte{})
	w, err := zstd.NewWriter(buf, zstd.WithEncoderLevel(zstd.SpeedBestCompression))
	if err != nil {
		return nil, 0, err
	}
	num, err := w.Write(data)
	if err != nil {
		_ = w.Close()
		return nil, 0, err
	}
	if err := w.Close(); err != nil {
		return nil, 0, err
	}
	return buf.Bytes(), num, nil
}

// DeCompress applies zstd decompression to data.
//
// DeCompress 对数据进行 zstd 解压。
func DeCompress(data []byte) ([]byte, error) {
	buf := bytes.NewBuffer(data)
	decoder, err := zstd.NewReader(buf, zstd.IgnoreChecksum(true))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(decoder)
}

// ---------------------------------------------------------------------------
// Internal helpers
// 内部辅助函数
// ---------------------------------------------------------------------------

// ReadArchiveFiles extracts the regular files as seen by the package operator.
func ReadArchiveFiles(release []byte) (map[string][]byte, error) {
	decompressData, err := DeCompress(release)
	if err != nil {
		return nil, fmt.Errorf("decompress data failed: %w", err)
	}
	info, err := tarutil.ReadTarInfo(decompressData)
	if err != nil {
		return nil, fmt.Errorf("read tar info failed: %w", err)
	}

	return info.Files, nil
}

func parseSecret(s *corev1.Secret) (*Package, error) {
	if !saolaconsts.IsPackageProject(s.Labels[zeusv1.LabelProject]) || len(s.Data[Release]) == 0 {
		return nil, fmt.Errorf("Secret %q is not an OpenSaola package Secret", s.Name)
	}
	files, err := ReadArchiveFiles(s.Data[Release])
	if err != nil {
		return nil, err
	}
	var metadata Metadata
	if err = yaml.Unmarshal(files["metadata.yaml"], &metadata); err != nil {
		return nil, fmt.Errorf("unmarshal metadata failed: %w", err)
	}

	return packageFromSecret(s, files, &metadata), nil
}

func packageFromSecretMetadata(s metav1.Object) *Package {
	return packageFromObjectMetadata(s, map[string][]byte{}, &Metadata{
		Name:    s.GetLabels()[zeusv1.LabelComponent],
		Version: s.GetLabels()[zeusv1.LabelPackageVersion],
	})
}

func packageFromSecret(s *corev1.Secret, files map[string][]byte, metadata *Metadata) *Package {
	return packageFromObjectMetadata(s, files, metadata)
}

func packageFromObjectMetadata(s metav1.Object, files map[string][]byte, metadata *Metadata) *Package {
	labels := s.GetLabels()
	return &Package{
		Name:      s.GetName(),
		Created:   s.GetCreationTimestamp().Format(time.DateTime),
		Files:     files,
		Component: labels[zeusv1.LabelComponent],
		Metadata:  metadata,
		Enabled:   labels[zeusv1.LabelEnabled] == "true",
	}
}
