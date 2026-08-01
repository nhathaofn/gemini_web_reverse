package geminiweb

import (
	"errors"
	"strings"
	"testing"
)

func TestToolEnvelopeParserEmitsValidatedCallsInModelOrder(t *testing.T) {
	plan := testToolPlan(t)
	output := toolEnvelope(plan, `{"calls":[{"name":"search_documents","arguments":{"query":"first"}},{"name":"search_documents","arguments":{"query":"second"}}]}`)
	parsed, err := ParseToolOutput(plan, output)
	if err != nil {
		t.Fatalf("ParseToolOutput() error = %v", err)
	}
	if parsed.Text != "" || len(parsed.Calls) != 2 {
		t.Fatalf("parsed output = %#v", parsed)
	}
	if parsed.Calls[0].Name != "search_documents" || string(parsed.Calls[0].Arguments) != `{"query":"first"}` || string(parsed.Calls[1].Arguments) != `{"query":"second"}` {
		t.Fatalf("parsed calls = %#v", parsed.Calls)
	}
	if parsed.Calls[0].ID == "" || parsed.Calls[0].ID == parsed.Calls[1].ID {
		t.Fatalf("internal call IDs must be request-local and unique: %#v", parsed.Calls)
	}
}

func TestToolEnvelopeParserHandlesUpstreamChunkBoundariesWithoutBufferingText(t *testing.T) {
	plan := testToolPlan(t)
	parser := NewToolEnvelopeParser(plan)
	chunks := []string{
		"ordinary text ",
		"<GWR_TOOL",
		"_CALLS nonce=\"" + plan.nonceValue()[:17],
		plan.nonceValue()[17:] + "\">{\"calls\":[{\"name\":\"search_documents\",",
		"\"arguments\":{\"query\":\"split envelope\"}}]}",
		"</GWR_TOOL_CALLS> trailing text",
	}
	parsed := collectToolParserOutput(t, parser, chunks...)
	if got, want := parsed.Text, "ordinary text  trailing text"; got != want {
		t.Fatalf("streamed ordinary text = %q, want %q", got, want)
	}
	if len(parsed.Calls) != 1 || string(parsed.Calls[0].Arguments) != `{"query":"split envelope"}` {
		t.Fatalf("streamed tool calls = %#v", parsed.Calls)
	}
}

func TestToolEnvelopeParserRejectsInvalidEnvelopeAndArguments(t *testing.T) {
	for _, tc := range []struct {
		name       string
		output     func(*ToolRequestPlan) string
		wantReason string
	}{
		{
			name: "wrong nonce",
			output: func(plan *ToolRequestPlan) string {
				return `<GWR_TOOL_CALLS nonce="not-the-request-nonce">{"calls":[{"name":"search_documents","arguments":{"query":"x"}}]}</GWR_TOOL_CALLS>`
			},
			wantReason: toolFailureNonceMismatch,
		},
		{
			name: "invalid JSON",
			output: func(plan *ToolRequestPlan) string {
				return toolEnvelope(plan, `{"calls":[}`)
			},
			wantReason: toolFailureEnvelopeInvalid,
		},
		{
			name: "missing closing marker",
			output: func(plan *ToolRequestPlan) string {
				return `<GWR_TOOL_CALLS nonce="` + plan.nonceValue() + `">{"calls":[{"name":"search_documents","arguments":{"query":"x"}}]}`
			},
			wantReason: toolFailureEnvelopeInvalid,
		},
		{
			name: "unknown tool",
			output: func(plan *ToolRequestPlan) string {
				return toolEnvelope(plan, `{"calls":[{"name":"delete_everything","arguments":{}}]}`)
			},
			wantReason: toolFailureNotAllowed,
		},
		{
			name: "missing arguments",
			output: func(plan *ToolRequestPlan) string {
				return toolEnvelope(plan, `{"calls":[{"name":"search_documents"}]}`)
			},
			wantReason: toolFailureEnvelopeInvalid,
		},
		{
			name: "arguments are not an object",
			output: func(plan *ToolRequestPlan) string {
				return toolEnvelope(plan, `{"calls":[{"name":"search_documents","arguments":[]}]}`)
			},
			wantReason: toolFailureArgumentsInvalid,
		},
		{
			name: "schema validation failure",
			output: func(plan *ToolRequestPlan) string {
				return toolEnvelope(plan, `{"calls":[{"name":"search_documents","arguments":{"other":"x"}}]}`)
			},
			wantReason: toolFailureSchemaInvalid,
		},
		{
			name: "second envelope is not allowed",
			output: func(plan *ToolRequestPlan) string {
				valid := toolEnvelope(plan, `{"calls":[{"name":"search_documents","arguments":{"query":"one"}}]}`)
				return valid + toolEnvelope(plan, `{"calls":[{"name":"search_documents","arguments":{"query":"two"}}]}`)
			},
			wantReason: toolFailureEnvelopeInvalid,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Construct the output and parser from the same plan: the nonce must
			// bind a single request rather than a test-global value.
			plan := testToolPlan(t)
			_, err := ParseToolOutput(plan, tc.output(plan))
			requireToolParseReason(t, err, tc.wantReason)
		})
	}
}

func TestToolEnvelopeParserLeavesRawJSONAndMarkdownAsOrdinaryText(t *testing.T) {
	plan := testToolPlan(t)
	text := "Here is ordinary JSON: {\"calls\":[{\"name\":\"search_documents\"}]}\n```json\n{\"query\":\"not a tool call\"}\n```"
	parsed, err := ParseToolOutput(plan, text)
	if err != nil {
		t.Fatalf("ParseToolOutput() error = %v", err)
	}
	if parsed.Text != text || len(parsed.Calls) != 0 {
		t.Fatalf("raw JSON became a tool call: %#v", parsed)
	}
}

func TestToolEnvelopeParserEnforcesOutputSafetyLimits(t *testing.T) {
	t.Run("oversized envelope", func(t *testing.T) {
		config := enabledToolEmulationConfig()
		config.MaxEnvelopeBytes = 128
		plan := testToolPlanForSchema(t, `{"type":"object","properties":{"query":{"type":"string"}},"required":["query"]}`, config)
		_, err := ParseToolOutput(plan, toolEnvelope(plan, `{"calls":[{"name":"search_documents","arguments":{"query":"`+strings.Repeat("x", 256)+`"}}]}`))
		requireToolParseReason(t, err, toolFailureEnvelopeInvalid)
	})
	t.Run("oversized arguments", func(t *testing.T) {
		config := enabledToolEmulationConfig()
		config.MaxArgumentsBytes = 16
		plan := testToolPlanForSchema(t, `{"type":"object","properties":{"query":{"type":"string"}},"required":["query"]}`, config)
		_, err := ParseToolOutput(plan, toolEnvelope(plan, `{"calls":[{"name":"search_documents","arguments":{"query":"never-log-this-model-output"}}]}`))
		requireToolParseReason(t, err, toolFailureArgumentsInvalid)
		if strings.Contains(err.Error(), "never-log-this-model-output") {
			t.Fatalf("tool parse error leaked raw model output: %v", err)
		}
	})
	t.Run("deeply nested arguments", func(t *testing.T) {
		config := enabledToolEmulationConfig()
		config.MaxArgumentsDepth = 2
		plan := testToolPlanForSchema(t, `{"type":"object","properties":{"query":{"type":"object"}}}`, config)
		_, err := ParseToolOutput(plan, toolEnvelope(plan, `{"calls":[{"name":"search_documents","arguments":{"query":{"one":{"two":true}}}}]}`))
		requireToolParseReason(t, err, toolFailureArgumentsInvalid)
	})
}

func collectToolParserOutput(t *testing.T, parser *ToolEnvelopeParser, chunks ...string) ToolParseResult {
	t.Helper()
	result := ToolParseResult{}
	for _, chunk := range chunks {
		parsed, err := parser.Push(chunk)
		if err != nil {
			t.Fatalf("ToolEnvelopeParser.Push(%q) error = %v", chunk, err)
		}
		result.Text += parsed.Text
		result.Calls = append(result.Calls, parsed.Calls...)
	}
	tail, err := parser.Close()
	if err != nil {
		t.Fatalf("ToolEnvelopeParser.Close() error = %v", err)
	}
	result.Text += tail.Text
	result.Calls = append(result.Calls, tail.Calls...)
	return result
}

func toolEnvelope(plan *ToolRequestPlan, payload string) string {
	return `<GWR_TOOL_CALLS nonce="` + plan.nonceValue() + `">` + payload + `</GWR_TOOL_CALLS>`
}

func requireToolParseReason(t *testing.T, err error, want string) {
	t.Helper()
	var toolErr *ToolEmulationError
	if !errors.As(err, &toolErr) || toolErr.Code != "tool_parse_failed" || toolErr.Reason != want {
		t.Fatalf("tool parse error = %#v, want reason %q", err, want)
	}
}
