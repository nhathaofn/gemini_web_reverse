package geminiweb

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestToolArgumentsValidatorEnforcesDeclaredSchema(t *testing.T) {
	for _, tc := range []struct {
		name       string
		schema     string
		arguments  string
		wantReason string
	}{
		{
			name:      "valid required string",
			schema:    `{"type":"object","properties":{"query":{"type":"string"}},"required":["query"],"additionalProperties":false}`,
			arguments: `{"query":"Gemini Web Runtime"}`,
		},
		{
			name:       "missing required property",
			schema:     `{"type":"object","properties":{"query":{"type":"string"}},"required":["query"],"additionalProperties":false}`,
			arguments:  `{}`,
			wantReason: toolFailureSchemaInvalid,
		},
		{
			name:       "wrong property type",
			schema:     `{"type":"object","properties":{"query":{"type":"string"}},"required":["query"]}`,
			arguments:  `{"query":4}`,
			wantReason: toolFailureSchemaInvalid,
		},
		{
			name:       "additional property is forbidden",
			schema:     `{"type":"object","properties":{"query":{"type":"string"}},"additionalProperties":false}`,
			arguments:  `{"query":"ok","unexpected":true}`,
			wantReason: toolFailureSchemaInvalid,
		},
		{
			name:      "nested object and array",
			schema:    `{"type":"object","properties":{"filter":{"type":"object","properties":{"tags":{"type":"array","items":{"type":"string"},"minItems":1}},"required":["tags"],"additionalProperties":false}},"required":["filter"],"additionalProperties":false}`,
			arguments: `{"filter":{"tags":["gemini","runtime"]}}`,
		},
		{
			name:       "enum rejects undeclared value",
			schema:     `{"type":"object","properties":{"scope":{"type":"string","enum":["public","internal"]}},"required":["scope"],"additionalProperties":false}`,
			arguments:  `{"scope":"secret"}`,
			wantReason: toolFailureSchemaInvalid,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plan := testToolPlanForSchema(t, tc.schema, enabledToolEmulationConfig())
			arguments, err := (ToolArgumentsValidator{plan: plan}).Validate("search_documents", json.RawMessage(tc.arguments))
			if tc.wantReason == "" {
				if err != nil {
					t.Fatalf("Validate() error = %v", err)
				}
				if string(arguments) != tc.arguments {
					t.Fatalf("validated arguments = %s, want %s", arguments, tc.arguments)
				}
				return
			}
			var toolErr *ToolEmulationError
			if !errors.As(err, &toolErr) || toolErr.Reason != tc.wantReason {
				t.Fatalf("Validate() error = %#v, want %q", err, tc.wantReason)
			}
		})
	}
}
