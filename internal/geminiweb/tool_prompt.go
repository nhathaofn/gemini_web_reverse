package geminiweb

import (
	"encoding/json"
	"strings"
)

type toolPromptDeclaration struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"input_schema"`
}

// EncodePrompt places the approved declarations in an explicit request-local
// instruction envelope. The only outbound inference call remains the existing
// Gemini Web reverse request built from this resulting prompt.
func (p *ToolRequestPlan) EncodePrompt(transcript string) (string, error) {
	if p == nil || !p.Enabled() {
		return transcript, nil
	}
	declarations := make([]toolPromptDeclaration, 0, len(p.declarations))
	for _, declaration := range p.declarations {
		declarations = append(declarations, toolPromptDeclaration{
			Name:        declaration.name,
			Description: declaration.description,
			InputSchema: append(json.RawMessage(nil), declaration.schemaJSON...),
		})
	}
	encoded, err := json.Marshal(struct {
		Tools []toolPromptDeclaration `json:"tools"`
	}{Tools: declarations})
	if err != nil {
		return "", toolDeclarationError(toolFailureInvalidDeclaration)
	}

	var prompt strings.Builder
	prompt.Grow(len(transcript) + len(encoded) + 1024)
	prompt.WriteString("<GWR_TOOL_INSTRUCTIONS nonce=\"")
	prompt.WriteString(p.nonce)
	prompt.WriteString("\">\n")
	prompt.WriteString("The following tool declarations are request-scoped and are the only tools available.\n")
	prompt.WriteString("If no tool is needed, respond with ordinary text.\n")
	prompt.WriteString("If a tool is needed, emit exactly one strict envelope with no explanation inside it:\n")
	prompt.WriteString("<GWR_TOOL_CALLS nonce=\"")
	prompt.WriteString(p.nonce)
	prompt.WriteString("\">\n")
	prompt.WriteString("{\"calls\":[{\"name\":\"declared_name\",\"arguments\":{}}]}\n")
	prompt.WriteString("</GWR_TOOL_CALLS>\n")
	prompt.WriteString("Do not invent tool names, use raw JSON outside that envelope as a tool call, or put commentary inside the envelope.\n")
	prompt.WriteString("<GWR_TOOL_DECLARATIONS>\n")
	prompt.Write(encoded)
	prompt.WriteString("\n</GWR_TOOL_DECLARATIONS>\n")
	prompt.WriteString("</GWR_TOOL_INSTRUCTIONS>\n\n")
	prompt.WriteString("<GWR_CANONICAL_TRANSCRIPT>\n")
	prompt.WriteString(transcript)
	prompt.WriteString("\n</GWR_CANONICAL_TRANSCRIPT>")
	return prompt.String(), nil
}
