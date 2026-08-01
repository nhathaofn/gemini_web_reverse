package domain

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
)

const (
	maxCanonicalToolNameBytes = 64
)

var canonicalToolNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)

// ToolDefinition is the approved CP-001 declaration supplied by the backend
// for one request. It has no execution behavior and no provider-specific
// protocol fields.
type ToolDefinition struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"input_schema"`
}

func (d ToolDefinition) Validate(field string) error {
	if strings.TrimSpace(d.Name) != d.Name || d.Name == "" {
		return invalidRequest(field+".name", "is required")
	}
	if len(d.Name) > maxCanonicalToolNameBytes || !canonicalToolNamePattern.MatchString(d.Name) {
		return invalidRequest(field+".name", "must use the canonical tool-name format")
	}
	if len(d.InputSchema) == 0 {
		return invalidRequest(field+".input_schema", "is required")
	}
	decoder := json.NewDecoder(bytes.NewReader(d.InputSchema))
	decoder.UseNumber()
	var schema any
	if err := decoder.Decode(&schema); err != nil {
		return invalidRequest(field+".input_schema", "must be valid JSON")
	}
	if err := ensureSingleJSONValue(decoder); err != nil {
		return invalidRequest(field+".input_schema", "must contain one JSON value")
	}
	if _, ok := schema.(map[string]any); !ok {
		return invalidRequest(field+".input_schema", "must be a JSON Schema object")
	}
	return nil
}

func validateToolDefinitions(definitions []ToolDefinition) error {
	seen := make(map[string]struct{}, len(definitions))
	for index, definition := range definitions {
		field := "tools[" + strconv.Itoa(index) + "]"
		if err := definition.Validate(field); err != nil {
			return err
		}
		if _, found := seen[definition.Name]; found {
			return invalidRequest(field+".name", "must be unique within the request")
		}
		seen[definition.Name] = struct{}{}
	}
	return nil
}
