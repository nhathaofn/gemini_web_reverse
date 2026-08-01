package domain

import (
	"errors"
	"fmt"
	"testing"
)

func TestDecodeGenerateRequestToolDeclarationsFollowCP001(t *testing.T) {
	validTool := `{"name":"search_documents","description":"Search internal documents","input_schema":{"type":"object","properties":{"query":{"type":"string"}},"required":["query"],"additionalProperties":false}}`
	secondTool := `{"name":"list_documents","input_schema":{"type":"object","properties":{}}}`
	for _, tc := range []struct {
		name       string
		tools      string
		allow      bool
		wantTools  int
		wantError  bool
		wantMarked bool
	}{
		{name: "no tools preserves existing request", allow: false, wantTools: 0, wantMarked: false},
		{name: "one valid tool", tools: "[" + validTool + "]", allow: true, wantTools: 1, wantMarked: true},
		{name: "multiple valid tools", tools: "[" + validTool + "," + secondTool + "]", allow: true, wantTools: 2, wantMarked: true},
		{name: "tools require opt in", tools: "[" + validTool + "]", allow: false, wantError: true},
		{name: "explicit empty tools require opt in", tools: "[]", allow: false, wantError: true},
		{name: "opt in with empty tools creates no declaration", tools: "[]", allow: true, wantTools: 0, wantMarked: true},
		{name: "duplicate names", tools: "[" + validTool + "," + validTool + "]", allow: true, wantError: true},
		{name: "invalid name", tools: `[{"name":"not-valid-name","input_schema":{"type":"object"}}]`, allow: true, wantError: true},
		{name: "schema must be object", tools: `[{"name":"lookup","input_schema":true}]`, allow: true, wantError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := canonicalToolRequestJSON(tc.tools, tc.allow)
			request, err := DecodeGenerateRequest([]byte(body))
			if tc.wantError {
				var validationErr *RequestValidationError
				if !errors.As(err, &validationErr) {
					t.Fatalf("DecodeGenerateRequest() error = %#v, want request validation error", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("DecodeGenerateRequest() error = %v", err)
			}
			if len(request.Tools) != tc.wantTools || request.toolsSpecified != tc.wantMarked {
				t.Fatalf("decoded tools = %#v, specified=%t; want count=%d specified=%t", request.Tools, request.toolsSpecified, tc.wantTools, tc.wantMarked)
			}
		})
	}
}

func TestToolDefinitionRejectsMalformedSchemaAndNames(t *testing.T) {
	for _, definition := range []ToolDefinition{
		{Name: "", InputSchema: []byte(`{"type":"object"}`)},
		{Name: " name", InputSchema: []byte(`{"type":"object"}`)},
		{Name: "name-with-dash", InputSchema: []byte(`{"type":"object"}`)},
		{Name: "lookup", InputSchema: nil},
		{Name: "lookup", InputSchema: []byte(`{"type":`)},
		{Name: "lookup", InputSchema: []byte(`[]`)},
	} {
		if err := definition.Validate("tools[0]"); err == nil {
			t.Fatalf("ToolDefinition.Validate() accepted %#v", definition)
		}
	}
}

func canonicalToolRequestJSON(tools string, allow bool) string {
	toolsProperty := ""
	if tools != "" {
		toolsProperty = `,"tools":` + tools
	}
	return fmt.Sprintf(`{"request_id":"tool-request","account":{"mode":"auto"},"model":{"mode":"policy","value":"auto"},"input":[{"role":"user","parts":[{"type":"text","text":"hello"}]}],"options":{"stream":false,"image_output":false,"allow_emulated_tool":%t},"conversation":null%s}`, allow, toolsProperty)
}
