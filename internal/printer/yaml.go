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

package printer

import (
	"io"

	"sigs.k8s.io/yaml"
)

// YAMLPrinter renders data as YAML.
//
// YAMLPrinter 将数据渲染为 YAML 格式。
type YAMLPrinter struct{}

func (p *YAMLPrinter) Print(w io.Writer, data interface{}) error {
	// Marshal using JSON field names and Kubernetes custom marshalers.
	// 使用 JSON 字段名及 Kubernetes 类型的自定义序列化。
	content, err := yaml.Marshal(data)
	if err != nil {
		return err
	}
	_, err = w.Write(content)
	return err
}
