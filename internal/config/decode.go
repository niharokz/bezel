package config

import (
	"encoding"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"
)

// decode copies a parsed YAML tree into v (a pointer), following `yaml:"name"`
// struct tags. Unknown keys are reported, so a typo in config.yml fails loudly
// instead of being ignored. A field tagged `yaml:",remain"` (a map[string]any)
// collects keys the struct does not name — that is how plugin options work.
func decode(node any, v any) error {
	return decodeValue(node, reflect.ValueOf(v).Elem(), "")
}

var textUnmarshaler = reflect.TypeOf((*encoding.TextUnmarshaler)(nil)).Elem()

// decodeValue puts one YAML value into a Go value of any kind, or says where it does not fit.
func decodeValue(node any, v reflect.Value, path string) error {
	if node == nil {
		return nil // keep the default
	}
	if v.CanAddr() && v.Addr().Type().Implements(textUnmarshaler) {
		s, ok := asString(node)
		if !ok {
			return fmt.Errorf("%s: expected a single value", where(path))
		}
		return v.Addr().Interface().(encoding.TextUnmarshaler).UnmarshalText([]byte(s))
	}
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			v.Set(reflect.New(v.Type().Elem()))
		}
		return decodeValue(node, v.Elem(), path)
	case reflect.String:
		s, ok := asString(node)
		if !ok {
			return fmt.Errorf("%s: expected text", where(path))
		}
		v.SetString(s)
	case reflect.Bool:
		s, _ := asString(node)
		b, ok := parseBool(s)
		if !ok {
			return fmt.Errorf("%s: expected true or false, got %q", where(path), s)
		}
		v.SetBool(b)
	case reflect.Int, reflect.Int64, reflect.Int32:
		s, _ := asString(node)
		n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
		if err != nil {
			return fmt.Errorf("%s: expected a whole number, got %q", where(path), s)
		}
		v.SetInt(n)
	case reflect.Float64:
		s, _ := asString(node)
		f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
		if err != nil {
			return fmt.Errorf("%s: expected a number, got %q", where(path), s)
		}
		v.SetFloat(f)
	case reflect.Slice:
		list, ok := node.([]any)
		if !ok {
			if s, isStr := asString(node); isStr && v.Type().Elem().Kind() == reflect.String {
				list = []any{s} // allow "show: memory" as a one-item list
			} else {
				return fmt.Errorf("%s: expected a list", where(path))
			}
		}
		out := reflect.MakeSlice(v.Type(), len(list), len(list))
		for i, item := range list {
			if err := decodeValue(item, out.Index(i), fmt.Sprintf("%s[%d]", path, i)); err != nil {
				return err
			}
		}
		v.Set(out)
	case reflect.Map:
		m, ok := node.(map[string]any)
		if !ok {
			return fmt.Errorf("%s: expected a set of key: value pairs", where(path))
		}
		if v.IsNil() {
			v.Set(reflect.MakeMap(v.Type()))
		}
		for k, item := range m {
			ev := reflect.New(v.Type().Elem()).Elem()
			if err := decodeValue(item, ev, join(path, k)); err != nil {
				return err
			}
			v.SetMapIndex(reflect.ValueOf(k), ev)
		}
	case reflect.Interface:
		v.Set(reflect.ValueOf(plain(node)))
	case reflect.Struct:
		m, ok := node.(map[string]any)
		if !ok {
			return fmt.Errorf("%s: expected a set of key: value pairs", where(path))
		}
		return decodeStruct(m, v, path)
	default:
		return fmt.Errorf("%s: unsupported field type %s", where(path), v.Type())
	}
	return nil
}

// decodeStruct fills a struct from a YAML map and refuses keys it does not know.
func decodeStruct(m map[string]any, v reflect.Value, path string) error {
	t := v.Type()
	known := map[string]bool{}
	var remain reflect.Value
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		name, opt, _ := strings.Cut(f.Tag.Get("yaml"), ",")
		if opt == "remain" {
			remain = v.Field(i)
			continue
		}
		if name == "-" {
			continue
		}
		if name == "" {
			name = strings.ToLower(f.Name)
		}
		known[name] = true
		if node, ok := m[name]; ok {
			if err := decodeValue(node, v.Field(i), join(path, name)); err != nil {
				return err
			}
		}
	}
	var unknown []string
	for k := range m {
		if !known[k] {
			unknown = append(unknown, k)
		}
	}
	sort.Strings(unknown)
	if len(unknown) == 0 {
		return nil
	}
	if remain.IsValid() {
		if remain.IsNil() {
			remain.Set(reflect.MakeMap(remain.Type()))
		}
		for _, k := range unknown {
			remain.SetMapIndex(reflect.ValueOf(k), reflect.ValueOf(plain(m[k])))
		}
		return nil
	}
	return fmt.Errorf("%s: unknown setting %q", where(path), unknown[0])
}

// plain converts a parsed node into ordinary Go values for map[string]any:
// unquoted true/false become bools and numbers become int or float64.
func plain(node any) any {
	switch n := node.(type) {
	case quoted:
		return string(n)
	case string:
		if b, ok := parseBool(n); ok {
			return b
		}
		if i, err := strconv.Atoi(n); err == nil {
			return i
		}
		if f, err := strconv.ParseFloat(n, 64); err == nil && strings.ContainsAny(n, ".eE") {
			return f
		}
		return n
	case []any:
		out := make([]any, len(n))
		for i := range n {
			out[i] = plain(n[i])
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(n))
		for k, x := range n {
			out[k] = plain(x)
		}
		return out
	}
	return node
}

func asString(node any) (string, bool) {
	switch n := node.(type) {
	case string:
		return n, true
	case quoted:
		return string(n), true
	}
	return "", false
}

func parseBool(s string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "true", "yes", "on":
		return true, true
	case "false", "no", "off":
		return false, true
	}
	return false, false
}

func join(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}

func where(path string) string {
	if path == "" {
		return "config"
	}
	return path
}
