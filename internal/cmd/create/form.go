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
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/harmonycloud/saola-cli/internal/lang"
	"github.com/harmonycloud/saola-cli/internal/necessary"
)

type choice struct {
	label string
	value any
}

// Keep the original JSON type even when two choices have the same display text.
func choices(f necessary.Field) []choice {
	var options []choice
	switch {
	case f.Schema.Enum != nil:
		for _, value := range f.Schema.Enum.Values {
			options = append(options, choice{fmt.Sprint(value), value})
		}
	case len(f.Schema.OneOf) > 0:
		for _, alt := range f.Schema.OneOf {
			if alt.Const == nil {
				return nil
			}
			label := alt.Title
			if label == "" {
				label = fmt.Sprint(*alt.Const)
			}
			options = append(options, choice{label, *alt.Const})
		}
	case f.Type() == "boolean":
		options = []choice{{"false", false}, {"true", true}}
	}
	return options
}

func promptField(f necessary.Field) (any, error) {
	s := f.Schema
	if f.UI["ui:widget"] == "hidden" && f.Default != nil && f.Type() != "array" {
		return *f.Default, nil
	}
	title := strings.TrimPrefix(f.Path, "spec.necessary.")
	if s.Title != "" {
		title = s.Title + " (" + title + ")"
	}
	if f.Type() == "array" {
		if s.MinItems != nil && s.MaxItems != nil && *s.MinItems == *s.MaxItems {
			return *s.MinItems, nil
		}
		title += lang.T(" 数量", " item count")
	}
	if opts := choices(f); len(opts) > 0 && !f.Secret() {
		selected := 0
		var items []huh.Option[int]
		for i, opt := range opts {
			items = append(items, huh.NewOption(opt.label, i))
			if f.Default != nil && reflect.DeepEqual(*f.Default, opt.value) {
				selected = i
			}
		}
		if err := huh.NewSelect[int]().Title(title).Description(s.Description).Options(items...).Value(&selected).Run(); err != nil {
			return nil, err
		}
		return opts[selected].value, nil
	}
	value := ""
	if f.Type() == "array" {
		value = strconv.Itoa(f.ArrayLength())
	} else if f.Default != nil {
		value = fmt.Sprint(*f.Default)
	}
	placeholder, _ := f.UI["ui:placeholder"].(string)
	input := huh.NewInput().Title(title).Description(s.Description).Placeholder(placeholder).Value(&value)
	if f.Secret() {
		input.EchoMode(huh.EchoModePassword)
	}
	if err := input.Validate(func(text string) error {
		_, err := parseField(f, text)
		return err
	}).Run(); err != nil {
		return nil, err
	}
	return parseField(f, value)
}

func parseField(f necessary.Field, text string) (any, error) {
	var result any = text
	switch f.Type() {
	case "array":
		n, err := strconv.Atoi(strings.TrimSpace(text))
		s := f.Schema
		if err != nil || n < 0 || (s.MinItems != nil && n < *s.MinItems) || (s.MaxItems != nil && n > *s.MaxItems) {
			return nil, fmt.Errorf("%s: %s", f.Path, lang.T("数组长度无效", "invalid item count"))
		}
		return n, nil
	case "integer", "number":
		var n json.Number
		text = strings.TrimSpace(text)
		if len(text) == 0 || text[0] == '"' || json.Unmarshal([]byte(text), &n) != nil || n == "" {
			return nil, fmt.Errorf("%s: %s", f.Path, lang.T("请输入有效数字", "enter a valid number"))
		}
		result = n
	}
	if err := necessary.Validate(f.Schema, result, f.Path); err != nil {
		return nil, err
	}
	return result, nil
}
