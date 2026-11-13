// Package schema derives JSON Schemas from the Go types that qbt-ai writes to
// stdout. The generated schemas are the published output contract: they are
// committed under schema/, embedded in `qbt-ai schema`, and every command's
// real output is validated against them in tests.
package schema

import (
	"encoding/json"
	"reflect"
	"strings"
	"time"
)

// Schema is a JSON Schema fragment.
type Schema = map[string]any

// Generator collects named definitions while reflecting over types.
type Generator struct {
	Definitions map[string]Schema
}

// NewGenerator returns an empty generator.
func NewGenerator() *Generator {
	return &Generator{Definitions: map[string]Schema{}}
}

var (
	timeType       = reflect.TypeOf(time.Time{})
	rawMessageType = reflect.TypeOf(json.RawMessage{})
)

// Ref registers the type of v (a struct value or pointer to one) as a named
// definition and returns a {"$ref": ...} schema pointing at it.
func (g *Generator) Ref(v any) Schema {
	t := reflect.TypeOf(v)
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return g.typeSchema(t)
}

// Name returns the definition name for the type of v.
func Name(v any) string {
	t := reflect.TypeOf(v)
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t.Name()
}

func (g *Generator) typeSchema(t reflect.Type) Schema {
	switch {
	case t == timeType:
		return Schema{"type": "string", "format": "date-time"}
	case t == rawMessageType:
		return Schema{}
	}
	switch t.Kind() {
	case reflect.Pointer:
		return nullable(g.typeSchema(t.Elem()))
	case reflect.String:
		return Schema{"type": "string"}
	case reflect.Bool:
		return Schema{"type": "boolean"}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return Schema{"type": "integer"}
	case reflect.Float32, reflect.Float64:
		return Schema{"type": "number"}
	case reflect.Slice, reflect.Array:
		return Schema{"type": "array", "items": g.typeSchema(t.Elem())}
	case reflect.Map:
		return Schema{"type": "object", "additionalProperties": g.typeSchema(t.Elem())}
	case reflect.Interface:
		return Schema{}
	case reflect.Struct:
		name := t.Name()
		if name == "" {
			return g.structSchema(t)
		}
		if _, ok := g.Definitions[name]; !ok {
			g.Definitions[name] = Schema{} // placeholder breaks recursion
			g.Definitions[name] = g.structSchema(t)
		}
		return Schema{"$ref": "#/definitions/" + name}
	default:
		panic("schema: unsupported kind " + t.Kind().String() + " in " + t.String())
	}
}

func nullable(s Schema) Schema {
	if ref, ok := s["$ref"]; ok {
		return Schema{"anyOf": []any{Schema{"$ref": ref}, Schema{"type": "null"}}}
	}
	if typ, ok := s["type"].(string); ok {
		out := Schema{}
		for k, v := range s {
			out[k] = v
		}
		out["type"] = []any{typ, "null"}
		return out
	}
	return s
}

func (g *Generator) structSchema(t reflect.Type) Schema {
	props := Schema{}
	required := []any{}
	g.collectFields(t, props, &required)
	return Schema{
		"type":                 "object",
		"properties":           props,
		"required":             required,
		"additionalProperties": false,
	}
}

func (g *Generator) collectFields(t reflect.Type, props Schema, required *[]any) {
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		tag := f.Tag.Get("json")
		if tag == "-" {
			continue
		}
		name, opts, _ := strings.Cut(tag, ",")
		if f.Anonymous && name == "" {
			ft := f.Type
			for ft.Kind() == reflect.Pointer {
				ft = ft.Elem()
			}
			if ft.Kind() == reflect.Struct {
				g.collectFields(ft, props, required)
				continue
			}
		}
		if name == "" {
			name = f.Name
		}
		s := g.typeSchema(f.Type)
		if desc := f.Tag.Get("desc"); desc != "" {
			s = withKey(s, "description", desc)
		}
		if enum := f.Tag.Get("enum"); enum != "" {
			vals := []any{}
			for _, v := range strings.Split(enum, ",") {
				vals = append(vals, v)
			}
			if f.Type.Kind() == reflect.Pointer {
				vals = append(vals, nil)
			}
			s = withKey(s, "enum", vals)
		}
		props[name] = s
		if !strings.Contains(opts, "omitempty") {
			*required = append(*required, name)
		}
	}
}

// withKey returns a copy of s with one extra key. A bare $ref is wrapped in
// allOf so that the annotation is legal in every JSON Schema draft.
func withKey(s Schema, key string, value any) Schema {
	out := Schema{}
	if ref, ok := s["$ref"]; ok && len(s) == 1 {
		out["allOf"] = []any{Schema{"$ref": ref}}
	} else {
		for k, v := range s {
			out[k] = v
		}
	}
	out[key] = value
	return out
}

// PropertyNames returns the JSON property names of a struct type in
// declaration order. It is used to validate --fields and --sort values.
func PropertyNames(v any) []string {
	t := reflect.TypeOf(v)
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	var names []string
	var walk func(reflect.Type)
	walk = func(t reflect.Type) {
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			if !f.IsExported() {
				continue
			}
			tag := f.Tag.Get("json")
			if tag == "-" {
				continue
			}
			name, _, _ := strings.Cut(tag, ",")
			if f.Anonymous && name == "" && f.Type.Kind() == reflect.Struct {
				walk(f.Type)
				continue
			}
			if name == "" {
				name = f.Name
			}
			names = append(names, name)
		}
	}
	walk(t)
	return names
}
