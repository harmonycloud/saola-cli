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
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// Field describes one prompt. For an array the prompt chooses its length.
type Field struct {
	Path    string
	Schema  *jsonschema.Schema
	UI      map[string]any
	Default *any
}

func (f Field) Type() string {
	if f.Schema.Types != nil {
		if types := f.Schema.Types.ToStrings(); len(types) == 1 {
			return types[0]
		}
	}
	return ""
}

func (f Field) Secret() bool {
	return f.UI["ui:widget"] == "password" || f.Schema.WriteOnly || strings.HasSuffix(strings.ToLower(f.Path), ".password")
}

// Fill walks the business fields in UI order, validating cross-field rules
// after assembly. The preview is built separately so masking cannot alter data.
func (form *Form) Fill(ask func(Field) (any, error)) (values, preview map[string]any, err error) {
	ui, _ := form.fields["uiSchema"].(map[string]any)
	w := walker{ask: ask, remaining: maxFormFields}
	value, shown, err := w.read(Field{Path: necessaryPath, Schema: form.Root, UI: ui}, form.fields)
	if err != nil {
		return nil, nil, err
	}
	if err = Validate(form.Root, value, necessaryPath); err != nil {
		return nil, nil, err
	}
	values, ok := value.(map[string]any)
	if !ok {
		return nil, nil, fmt.Errorf("%s: expected an object", necessaryPath)
	}
	preview, _ = shown.(map[string]any)
	return values, preview, nil
}

// Limit expansion of nested arrays and recursive references in a package.
const maxFormFields = 10000

type walker struct {
	ask       func(Field) (any, error)
	remaining int
}

func (w *walker) read(f Field, node map[string]any) (any, any, error) {
	w.remaining--
	if w.remaining < 0 || len(f.Path) > 4096 {
		return nil, nil, fmt.Errorf("%s: form too large or recursive", f.Path)
	}
	for f.Schema.Ref != nil {
		w.remaining--
		if w.remaining < 0 {
			return nil, nil, fmt.Errorf("%s: recursive schema", f.Path)
		}
		f.Schema = f.Schema.Ref
	}
	s := f.Schema
	if f.Default == nil {
		f.Default = s.Default
	}
	if s.Const != nil {
		return *s.Const, mask(f, *s.Const), nil
	}
	switch f.Type() {
	case "object":
		data, preview := map[string]any{}, map[string]any{}
		var defaults map[string]any
		if f.Default != nil {
			var ok bool
			defaults, ok = (*f.Default).(map[string]any)
			if !ok {
				return nil, nil, fmt.Errorf("%s: expected object default", f.Path)
			}
		}
		for _, name := range f.order() {
			child, _ := node[name].(map[string]any)
			ui, _ := child["uiSchema"].(map[string]any)
			if ui == nil {
				ui, _ = f.UI[name].(map[string]any)
			}
			field := Field{Path: f.Path + "." + name, Schema: s.Properties[name], UI: ui}
			if d, ok := defaults[name]; ok {
				field.Default = &d
			}
			v, p, err := w.read(field, child)
			if err != nil {
				return nil, nil, err
			}
			data[name], preview[name] = v, p
		}
		return data, mask(f, preview), nil
	case "array":
		item, _ := s.Items.(*jsonschema.Schema)
		if item == nil {
			item = s.Items2020
		}
		n, err := w.ask(f)
		if err != nil {
			return nil, nil, err
		}
		count, ok := n.(int)
		if !ok || count < 0 || count > w.remaining || (count > 0 && item == nil) {
			return nil, nil, fmt.Errorf("%s: invalid array length or unsupported items schema", f.Path)
		}
		ui, _ := f.UI["items"].(map[string]any)
		var defaults []any
		if f.Default != nil {
			var ok bool
			defaults, ok = (*f.Default).([]any)
			if !ok {
				return nil, nil, fmt.Errorf("%s: expected array default", f.Path)
			}
		}
		data, preview := []any{}, []any{}
		for i := range count {
			field := Field{Path: fmt.Sprintf("%s[%d]", f.Path, i), Schema: item, UI: ui}
			if i < len(defaults) {
				field.Default = &defaults[i]
			}
			v, p, err := w.read(field, nil)
			if err != nil {
				return nil, nil, err
			}
			data, preview = append(data, v), append(preview, p)
		}
		return data, mask(f, preview), nil
	default:
		value, err := w.ask(f)
		return value, mask(f, value), err
	}
}

func mask(f Field, value any) any {
	if f.Secret() {
		return "******"
	}
	return value
}

func (f Field) order() []string {
	remaining := maps.Clone(f.Schema.Properties)
	var names []string
	order, _ := f.UI["ui:order"].([]any)
	for _, key := range order {
		name, ok := key.(string)
		if ok && remaining[name] != nil {
			names = append(names, name)
			delete(remaining, name)
		}
	}
	return append(names, slices.Sorted(maps.Keys(remaining))...)
}

// ArrayLength gives a starting length, never an allocation based on untrusted input.
func (f Field) ArrayLength() int {
	if f.Default != nil {
		if a, ok := (*f.Default).([]any); ok {
			return len(a)
		}
	}
	if f.Schema.MinItems != nil {
		return *f.Schema.MinItems
	}
	if f.Schema.MaxItems != nil && *f.Schema.MaxItems == 0 {
		return 0
	}
	return 1
}
