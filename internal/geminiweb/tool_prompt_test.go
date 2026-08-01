package geminiweb

import (
	"strings"
	"testing"
)

func TestToolPromptEncoderKeepsNonceDeclarationsAndSchema(t *testing.T) {
	plan := testToolPlan(t)
	prompt, err := plan.EncodePrompt("<runtime-role:user>\nfind a document")
	if err != nil {
		t.Fatalf("EncodePrompt() error = %v", err)
	}
	if strings.Count(prompt, plan.nonceValue()) != 2 {
		t.Fatalf("prompt nonce count = %d, want 2", strings.Count(prompt, plan.nonceValue()))
	}
	for _, want := range []string{
		"<GWR_TOOL_INSTRUCTIONS nonce=\"" + plan.nonceValue() + "\">",
		"<GWR_TOOL_CALLS nonce=\"" + plan.nonceValue() + "\">",
		"search_documents",
		"input_schema",
		"query",
		"additionalProperties",
		"<GWR_CANONICAL_TRANSCRIPT>",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt is missing %q: %q", want, prompt)
		}
	}
	if strings.Contains(prompt, "SID=test-session") || strings.Contains(prompt, "Authorization:") {
		t.Fatalf("prompt contains credential-like text: %q", prompt)
	}
}
