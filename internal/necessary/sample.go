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
	"fmt"
	"strings"

	kjson "sigs.k8s.io/json"
)

// Sample produces an offline rendering context only. Never call it to submit a MID.
func (form *Form) Sample() (map[string]any, error) {
	data, _, err := form.Fill(sample)
	if err != nil {
		return nil, fmt.Errorf("offline sample: %w", err)
	}
	// Match the controller's template types. In particular, a json.Number("0")
	// would be a truthy string in a Go template instead of a numeric zero.
	raw, err := json.Marshal(data)
	if err != nil {
		return nil, fmt.Errorf("encode offline sample: %w", err)
	}
	var typed map[string]any
	if err = kjson.UnmarshalCaseSensitivePreserveInts(raw, &typed); err != nil {
		return nil, fmt.Errorf("decode offline sample: %w", err)
	}
	return typed, nil
}

func sample(f Field) (any, error) {
	s := f.Schema
	if f.Type() == "array" {
		return f.ArrayLength(), nil
	}
	if f.Default != nil {
		return *f.Default, nil
	}
	if len(s.Examples) > 0 {
		return s.Examples[0], nil
	}
	if s.Enum != nil && len(s.Enum.Values) > 0 {
		return s.Enum.Values[0], nil
	}
	for _, option := range s.OneOf {
		if option.Const != nil {
			return *option.Const, nil
		}
	}
	switch f.Type() {
	case "boolean":
		return false, nil
	case "integer", "number":
		if s.Minimum != nil {
			if s.Minimum.IsInt() && s.Minimum.Num().IsInt64() {
				return s.Minimum.Num().Int64(), nil
			}
			n, _ := s.Minimum.Float64()
			return n, nil
		}
		return 1, nil
	case "string":
		candidate := "SaolaValidate123"
		switch {
		case f.Path == necessaryPath+".repository":
			candidate = "registry.example.com"
		case strings.HasSuffix(f.Path, ".storageClass"):
			candidate = "standard"
		case strings.HasSuffix(f.Path, ".size"):
			candidate = "20Gi"
		}
		for _, value := range []string{candidate, "SaolaValidate123", "20Gi", "1", ""} {
			if s.Validate(value) == nil {
				return value, nil
			}
		}
	}
	return nil, fmt.Errorf("%s: cannot generate an offline value, provide a schema default or example", f.Path)
}
