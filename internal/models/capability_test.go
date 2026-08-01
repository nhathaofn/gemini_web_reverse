package models

import (
	"testing"

	"gemini-web-runtime/internal/domain"
)

func TestRequirementsForRequestInfersImageAndThinkingRequirements(t *testing.T) {
	request := validGenerateRequest()
	request.ModelSelector = domain.ModelSelector{Mode: domain.ModelSelectorPolicy, Value: "thinking"}
	request.Options.ImageOutput = true
	request.Input[0].Parts = append(request.Input[0].Parts, domain.Part{
		Type:       domain.PartTypeInlineData,
		InlineData: &domain.InlineData{MIMEType: "image/png", Data: "AA=="},
	})
	requirements, err := RequirementsForRequest(request)
	if err != nil {
		t.Fatalf("RequirementsForRequest() error = %v", err)
	}
	if !requirements.Text || !requirements.ImageInput || !requirements.ImageOutput || !requirements.Reasoning {
		t.Fatalf("requirements = %#v, want text/image-input/image-output/reasoning", requirements)
	}
	if !requirements.SatisfiedBy(domain.CapabilitySet{Text: true, ImageInput: true, ImageOutput: true, Reasoning: true}) {
		t.Fatal("matching capabilities were rejected")
	}
	if requirements.SatisfiedBy(domain.CapabilitySet{Text: true, ImageInput: true, ImageOutput: true}) {
		t.Fatal("missing reasoning capability was accepted")
	}
}

func TestInferCapabilitiesFromIDIsConservativeAndDynamic(t *testing.T) {
	capabilities := InferCapabilitiesFromID("gemini-discovered-thinking-image")
	if !capabilities.Text || !capabilities.Reasoning || !capabilities.ImageInput || !capabilities.ImageOutput {
		t.Fatalf("capabilities = %#v, want explicit ID markers only", capabilities)
	}
	plain := InferCapabilitiesFromID("gemini-discovered")
	if !plain.Text || plain.Reasoning || plain.ImageInput || plain.Research {
		t.Fatalf("plain capabilities = %#v, want text only", plain)
	}
}

func TestRequirementsDoNotTreatPromptToolEmulationAsNativeModelCapability(t *testing.T) {
	request := validGenerateRequest()
	request.Options.AllowEmulatedTool = true
	request.Input = []domain.Message{
		{Role: domain.RoleAssistant, Parts: []domain.Part{{
			Type:     domain.PartTypeToolCall,
			ToolCall: &domain.ToolCall{ID: "call-1", Name: "search_documents", Arguments: []byte(`{"query":"x"}`)},
		}}},
		{Role: domain.RoleTool, Parts: []domain.Part{{
			Type:       domain.PartTypeToolResult,
			ToolResult: &domain.ToolResult{ToolCallID: "call-1", Content: []byte(`{"ok":true}`)},
		}}},
	}
	requirements, err := RequirementsForRequest(request)
	if err != nil {
		t.Fatalf("RequirementsForRequest() error = %v", err)
	}
	if requirements.ToolEmulation || !requirements.SatisfiedBy(domain.CapabilitySet{Text: true}) {
		t.Fatalf("prompt tool emulation incorrectly required a native model capability: %#v", requirements)
	}
}

func validGenerateRequest() domain.GenerateRequest {
	return domain.GenerateRequest{
		RequestID:     "req_models",
		AccountPolicy: domain.AccountPolicy{Mode: domain.AccountPolicyAuto},
		ModelSelector: domain.ModelSelector{Mode: domain.ModelSelectorPolicy, Value: "auto"},
		Input: []domain.Message{{
			Role:  domain.RoleUser,
			Parts: []domain.Part{{Type: domain.PartTypeText, Text: "fixture input"}},
		}},
		Options:      domain.GenerateOptions{Stream: false, ImageOutput: false},
		Conversation: nil,
	}
}
