package geminiweb

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"gemini-web-runtime/internal/domain"
)

func TestPrepareToolEmulationCreatesDistinctRequestScopedPlans(t *testing.T) {
	request := toolTestRequest()
	first, err := PrepareToolEmulation(request, enabledToolEmulationConfig())
	if err != nil {
		t.Fatalf("PrepareToolEmulation() first error = %v", err)
	}
	second, err := PrepareToolEmulation(request, enabledToolEmulationConfig())
	if err != nil {
		t.Fatalf("PrepareToolEmulation() second error = %v", err)
	}
	if !first.Enabled() || !second.Enabled() || first.nonceValue() == "" || first.nonceValue() == second.nonceValue() {
		t.Fatalf("request-scoped plans = %#v / %#v", first, second)
	}
	if declaration, found := first.declaration("search_documents"); !found || declaration.name != "search_documents" {
		t.Fatalf("allowlisted declaration = %#v, found=%t", declaration, found)
	}

	noTools := toolTestRequest()
	noTools.Tools = nil
	noTools.Options.AllowEmulatedTool = true
	plan, err := PrepareToolEmulation(noTools, ToolEmulationConfig{})
	if err != nil || plan != nil {
		t.Fatalf("empty opt-in plan = %#v, error = %v", plan, err)
	}

	historyWithoutDeclarations := toolTestRequest()
	historyWithoutDeclarations.Tools = nil
	historyWithoutDeclarations.Input = []domain.Message{{
		Role:  domain.RoleAssistant,
		Parts: []domain.Part{{Type: domain.PartTypeToolCall, ToolCall: &domain.ToolCall{Name: "search_documents", Arguments: json.RawMessage(`{"query":"x"}`)}}},
	}}
	if err := ValidateToolEmulationRequest(historyWithoutDeclarations, enabledToolEmulationConfig()); err == nil {
		t.Fatal("tool history unexpectedly passed without request-scoped declarations")
	}
}

func TestToolDeclarationValidationFailsClosed(t *testing.T) {
	for _, tc := range []struct {
		name    string
		request func(domain.GenerateRequest) domain.GenerateRequest
		config  ToolEmulationConfig
	}{
		{
			name:    "emulation disabled",
			request: func(request domain.GenerateRequest) domain.GenerateRequest { return request },
			config:  ToolEmulationConfig{RequireRequestOptIn: true, StrictEnvelope: true},
		},
		{
			name: "duplicate declaration",
			request: func(request domain.GenerateRequest) domain.GenerateRequest {
				request.Tools = append(request.Tools, request.Tools[0])
				return request
			},
			config: enabledToolEmulationConfig(),
		},
		{
			name: "schema has no strict root type",
			request: func(request domain.GenerateRequest) domain.GenerateRequest {
				request.Tools[0].InputSchema = json.RawMessage(`{}`)
				return request
			},
			config: enabledToolEmulationConfig(),
		},
		{
			name: "too many declarations",
			request: func(request domain.GenerateRequest) domain.GenerateRequest {
				second := request.Tools[0]
				second.Name = "list_documents"
				request.Tools = append(request.Tools, second)
				return request
			},
			config: ToolEmulationConfig{Enabled: true, RequireRequestOptIn: true, StrictEnvelope: true, MaxDeclarations: 1},
		},
		{
			name: "description exceeds configured limit",
			request: func(request domain.GenerateRequest) domain.GenerateRequest {
				request.Tools[0].Description = "long description"
				return request
			},
			config: ToolEmulationConfig{Enabled: true, RequireRequestOptIn: true, StrictEnvelope: true, MaxDescriptionBytes: 4},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := tc.request(toolTestRequest())
			err := ValidateToolEmulationRequest(request, tc.config)
			var toolErr *ToolEmulationError
			var requestErr *domain.RequestValidationError
			isToolDeclarationError := errors.As(err, &toolErr) && toolErr.Code == domain.ErrorInvalidRequest && toolErr.Reason == toolFailureInvalidDeclaration
			isCanonicalRequestError := errors.As(err, &requestErr)
			if !isToolDeclarationError && !isCanonicalRequestError {
				t.Fatalf("ValidateToolEmulationRequest() error = %#v, want safe invalid declaration", err)
			}
			if strings.Contains(err.Error(), "long description") {
				t.Fatalf("validation error leaked declaration content: %v", err)
			}
		})
	}
}

func toolTestRequest() domain.GenerateRequest {
	return domain.GenerateRequest{
		RequestID:     "tool-request",
		AccountPolicy: domain.AccountPolicy{Mode: domain.AccountPolicyAuto},
		ModelSelector: domain.ModelSelector{Mode: domain.ModelSelectorPolicy, Value: "auto"},
		Input: []domain.Message{{
			Role:  domain.RoleUser,
			Parts: []domain.Part{{Type: domain.PartTypeText, Text: "find a document"}},
		}},
		Options: domain.GenerateOptions{AllowEmulatedTool: true},
		Tools: []domain.ToolDefinition{{
			Name:        "search_documents",
			Description: "Search internal documents",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"query":{"type":"string"}},"required":["query"],"additionalProperties":false}`),
		}},
	}
}

func enabledToolEmulationConfig() ToolEmulationConfig {
	return ToolEmulationConfig{
		Enabled:             true,
		RequireRequestOptIn: true,
		StrictEnvelope:      true,
	}
}

func testToolPlan(t *testing.T) *ToolRequestPlan {
	t.Helper()
	plan, err := PrepareToolEmulation(toolTestRequest(), enabledToolEmulationConfig())
	if err != nil {
		t.Fatalf("PrepareToolEmulation() error = %v", err)
	}
	return plan
}

func testToolPlanForSchema(t *testing.T, schema string, config ToolEmulationConfig) *ToolRequestPlan {
	t.Helper()
	request := toolTestRequest()
	request.Tools[0].InputSchema = json.RawMessage(schema)
	plan, err := PrepareToolEmulation(request, config)
	if err != nil {
		t.Fatalf("PrepareToolEmulation() error = %v", err)
	}
	return plan
}
