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

package k8s

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"

	jsonpatch "github.com/evanphx/json-patch/v5"
	zeusv1 "github.com/harmonycloud/opensaola/api/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/yaml"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// ReadManifest preserves fields returned by newer API servers for JSON/YAML export.
// 读取 API 原始字段，导出时保留新版本服务端支持的字段。
func ReadManifest(ctx context.Context, cli client.Reader, kind, namespace, name string) (map[string]any, error) {
	if name == "" {
		list, err := ListManifests(ctx, cli, kind, namespace)
		if err != nil {
			return nil, err
		}
		return list.UnstructuredContent(), nil
	}
	obj := &unstructured.Unstructured{}
	obj.SetGroupVersionKind(zeusv1.GroupVersion.WithKind(kind))
	if err := cli.Get(ctx, client.ObjectKey{Namespace: namespace, Name: name}, obj); err != nil {
		return nil, fmt.Errorf("get %s %s/%s: %w", kind, namespace, name, err)
	}
	return obj.Object, nil
}

// ListManifests reads the API list and its metadata without typed conversion.
// 读取 API 资源列表及其元数据。
func ListManifests(ctx context.Context, cli client.Reader, kind, namespace string) (*unstructured.UnstructuredList, error) {
	list := &unstructured.UnstructuredList{}
	list.SetGroupVersionKind(zeusv1.GroupVersion.WithKind(kind + "List"))
	if err := cli.List(ctx, list, client.InNamespace(namespace)); err != nil {
		return nil, fmt.Errorf("list %s: %w", kind, err)
	}
	return list, nil
}

// EnrichedManifest applies only CLI changes to the original file. In particular,
// fields unknown to the linked Go types must survive a get/create round trip.
// 只把 CLI 补全的差异写回原始清单，保留服务端新字段。
func EnrichedManifest(raw []byte, kind string, before, after client.Object) (*unstructured.Unstructured, error) {
	input, err := yaml.ToJSON(raw)
	if err != nil {
		return nil, err
	}
	patch, err := client.MergeFrom(before).Data(after)
	if err != nil {
		return nil, err
	}
	merged, err := jsonpatch.MergePatch(input, patch)
	if err != nil {
		return nil, err
	}
	obj := &unstructured.Unstructured{}
	if err := yaml.Unmarshal(merged, &obj.Object); err != nil {
		return nil, err
	}
	expected := zeusv1.GroupVersion.WithKind(kind)
	if (obj.GetAPIVersion() != "" && obj.GetAPIVersion() != expected.GroupVersion().String()) ||
		(obj.GetKind() != "" && obj.GetKind() != expected.Kind) {
		return nil, fmt.Errorf("expected %s manifest, got %s", expected, obj.GroupVersionKind())
	}
	obj.SetGroupVersionKind(expected)
	return obj, nil
}

// ReadCreateManifest reads exactly one resource so a multi-document input cannot partially succeed.
// 读取单份清单，发现多个资源时在写入前报错。
func ReadCreateManifest(file string) ([]byte, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, fmt.Errorf("read file %q: %w", file, err)
	}
	defer func() { _ = f.Close() }()
	dec := yaml.NewYAMLOrJSONDecoder(f, 4096)
	var manifest []byte
	for {
		var doc json.RawMessage
		err := dec.Decode(&doc)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("parse manifest %q: %w", file, err)
		}
		if len(doc) == 0 || bytes.Equal(doc, []byte("null")) {
			continue
		}
		if manifest != nil {
			return nil, fmt.Errorf("%s contains multiple resources; supply one manifest at a time", file)
		}
		manifest = doc
	}
	if manifest == nil {
		return nil, fmt.Errorf("%s contains no resource", file)
	}
	return manifest, nil
}
