package models

import (
	"fmt"
	"strings"

	"gemini-web-runtime/internal/domain"
)

// Requirements are derived from the canonical request, never from a static
// model table. They are used both to filter account candidates and to score
// reverse-discovered model records.
type Requirements struct {
	Text          bool
	ImageInput    bool
	ImageOutput   bool
	Reasoning     bool
	Research      bool
	ToolEmulation bool
}

func RequirementsForRequest(request domain.GenerateRequest) (Requirements, error) {
	if err := request.Validate(); err != nil {
		return Requirements{}, err
	}
	requirements := Requirements{Text: true}
	for _, message := range request.Input {
		for _, part := range message.Parts {
			switch part.Type {
			case domain.PartTypeInlineData:
				if part.InlineData != nil && isImageMIMEType(part.InlineData.MIMEType) {
					requirements.ImageInput = true
				}
			case domain.PartTypeFileRef:
				if part.FileRef != nil && isImageMIMEType(part.FileRef.MIMEType) {
					requirements.ImageInput = true
				}
			}
		}
	}
	// Tool emulation is an application-level prompt/parser layer over the
	// reviewed text reverse path. It is not a native Gemini Web model
	// capability, so it must not make an otherwise text-capable dynamically
	// discovered model ineligible.
	requirements.ImageOutput = request.Options.ImageOutput
	requirements.Reasoning = strings.TrimSpace(request.Options.ReasoningEffort) != ""
	switch request.ModelSelector.Value {
	case "thinking":
		requirements.Reasoning = true
	case "image":
		requirements.ImageOutput = true
	case "research":
		requirements.Research = true
	}
	return requirements, nil
}

func (r Requirements) SatisfiedBy(capabilities domain.CapabilitySet) bool {
	return (!r.Text || capabilities.Text) &&
		(!r.ImageInput || capabilities.ImageInput) &&
		(!r.ImageOutput || capabilities.ImageOutput) &&
		(!r.Reasoning || capabilities.Reasoning) &&
		(!r.Research || capabilities.Research) &&
		(!r.ToolEmulation || capabilities.ToolEmulation)
}

func (r Requirements) String() string {
	return fmt.Sprintf("text=%t,image_input=%t,image_output=%t,reasoning=%t,research=%t,tool_emulation=%t", r.Text, r.ImageInput, r.ImageOutput, r.Reasoning, r.Research, r.ToolEmulation)
}

// InferCapabilitiesFromID is deliberately conservative. It augments dynamic
// bootstrap discovery with only explicit semantic markers in the discovered
// ID; it is not a static catalog and never maps aliases to a hidden model.
// A capability probe can later supply stronger per-account evidence.
func InferCapabilitiesFromID(modelID string) domain.CapabilitySet {
	modelID = strings.ToLower(strings.TrimSpace(modelID))
	capabilities := domain.CapabilitySet{Text: modelID != ""}
	if strings.Contains(modelID, "thinking") {
		capabilities.Reasoning = true
	}
	if strings.Contains(modelID, "research") {
		capabilities.Research = true
	}
	if strings.Contains(modelID, "image") {
		capabilities.ImageInput = true
		capabilities.ImageOutput = true
	}
	return capabilities
}

func MergeCapabilities(left, right domain.CapabilitySet) domain.CapabilitySet {
	return domain.CapabilitySet{
		Text:          left.Text || right.Text,
		ImageInput:    left.ImageInput || right.ImageInput,
		ImageOutput:   left.ImageOutput || right.ImageOutput,
		Reasoning:     left.Reasoning || right.Reasoning,
		Research:      left.Research || right.Research,
		ToolEmulation: left.ToolEmulation || right.ToolEmulation,
	}
}

func isImageMIMEType(value string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(value)), "image/")
}
