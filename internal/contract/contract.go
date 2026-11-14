// Package contract validates qbt-ai output documents against the published
// JSON Schemas. It is used only by tests: the unit-level contract tests and
// the integration tests share it so that both check the same contract.
package contract

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// Validator checks documents against the definitions of a schema document
// (the output of `qbt-ai schema`).
type Validator struct {
	doc      map[string]any
	compiled map[string]*jsonschema.Schema
}

// New builds a validator from the JSON of `qbt-ai schema`.
func New(schemaJSON []byte) (*Validator, error) {
	var doc map[string]any
	if err := json.Unmarshal(schemaJSON, &doc); err != nil {
		return nil, fmt.Errorf("schema document is not JSON: %w", err)
	}
	if _, ok := doc["definitions"].(map[string]any); !ok {
		return nil, fmt.Errorf("schema document has no definitions")
	}
	return &Validator{doc: doc, compiled: map[string]*jsonschema.Schema{}}, nil
}

// OutputRef returns the definition name of a command's success document.
func (v *Validator) OutputRef(path string) (string, error) {
	cmds, _ := v.doc["commands"].([]any)
	for _, c := range cmds {
		cmd, _ := c.(map[string]any)
		if cmd["path"] != path {
			continue
		}
		out, _ := cmd["output"].(map[string]any)
		ref, _ := out["$ref"].(string)
		if ref == "" {
			return "", fmt.Errorf("command %q has no output $ref", path)
		}
		return ref[len("#/definitions/"):], nil
	}
	return "", fmt.Errorf("command %q is not in the schema", path)
}

// MinVersion returns the oldest qBittorrent release a command works on.
func (v *Validator) MinVersion(path string) string {
	cmds, _ := v.doc["commands"].([]any)
	for _, c := range cmds {
		if cmd, ok := c.(map[string]any); ok && cmd["path"] == path {
			mv, _ := cmd["min_version"].(string)
			return mv
		}
	}
	return ""
}

// CommandPaths lists every command path in the schema document.
func (v *Validator) CommandPaths() []string {
	var out []string
	cmds, _ := v.doc["commands"].([]any)
	for _, c := range cmds {
		if cmd, ok := c.(map[string]any); ok {
			if p, ok := cmd["path"].(string); ok {
				out = append(out, p)
			}
		}
	}
	return out
}

func (v *Validator) compile(definition string) (*jsonschema.Schema, error) {
	if s, ok := v.compiled[definition]; ok {
		return s, nil
	}
	defs := v.doc["definitions"].(map[string]any)
	if _, ok := defs[definition]; !ok {
		return nil, fmt.Errorf("definition %q is not in the schema", definition)
	}
	root := map[string]any{
		"$schema":     "http://json-schema.org/draft-07/schema#",
		"definitions": defs,
		"$ref":        "#/definitions/" + definition,
	}
	c := jsonschema.NewCompiler()
	c.AssertFormat()
	url := "mem:///" + definition + ".json"
	if err := c.AddResource(url, root); err != nil {
		return nil, err
	}
	s, err := c.Compile(url)
	if err != nil {
		return nil, err
	}
	v.compiled[definition] = s
	return s, nil
}

// Validate checks one JSON document against a named definition.
func (v *Validator) Validate(definition string, document []byte) error {
	s, err := v.compile(definition)
	if err != nil {
		return err
	}
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(document))
	if err != nil {
		return fmt.Errorf("output is not a single JSON document: %w", err)
	}
	if err := s.Validate(inst); err != nil {
		return fmt.Errorf("output does not match definition %s: %w", definition, err)
	}
	return nil
}

// ValidatePartial checks that every element of the array at key in document
// is an object whose properties are a subset of the definition's and whose
// values match their property schemas. It is the check for --fields output.
func (v *Validator) ValidatePartial(definition string, element []byte) error {
	defs := v.doc["definitions"].(map[string]any)
	def, ok := defs[definition].(map[string]any)
	if !ok {
		return fmt.Errorf("definition %q is not in the schema", definition)
	}
	relaxed := map[string]any{}
	for k, val := range def {
		if k != "required" {
			relaxed[k] = val
		}
	}
	root := map[string]any{
		"$schema":     "http://json-schema.org/draft-07/schema#",
		"definitions": defs,
	}
	for k, val := range relaxed {
		root[k] = val
	}
	c := jsonschema.NewCompiler()
	c.AssertFormat()
	url := "mem:///partial-" + definition + ".json"
	if err := c.AddResource(url, root); err != nil {
		return err
	}
	s, err := c.Compile(url)
	if err != nil {
		return err
	}
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(element))
	if err != nil {
		return err
	}
	if err := s.Validate(inst); err != nil {
		return fmt.Errorf("projected element does not match definition %s: %w", definition, err)
	}
	return nil
}
