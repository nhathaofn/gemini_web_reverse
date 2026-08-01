package geminiweb

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"gemini-web-runtime/internal/domain"
	"gemini-web-runtime/internal/geminiweb/protocol"
)

func TestCompileCanonicalInputPreservesRoleOrderAndFileReferences(t *testing.T) {
	text, attachments, err := compileCanonicalInput([]domain.Message{
		{Role: domain.RoleSystem, Parts: []domain.Part{{Type: domain.PartTypeText, Text: "be concise"}}},
		{Role: domain.RoleUser, Parts: []domain.Part{
			{Type: domain.PartTypeText, Text: "summarize"},
			{Type: domain.PartTypeFileRef, FileRef: &domain.FileRef{ID: "file-1", Name: "notes.txt", MIMEType: "text/plain"}},
		}},
	})
	if err != nil {
		t.Fatalf("compileCanonicalInput() error = %v", err)
	}
	if got, want := text, "<runtime-role:system>\nbe concise\n\n<runtime-role:user>\nsummarize"; got != want {
		t.Fatalf("transcript = %q, want %q", got, want)
	}
	wantAttachments := []protocol.AttachmentReference{{ID: "file-1", Name: "notes.txt"}}
	if !reflect.DeepEqual(attachments, wantAttachments) {
		t.Fatalf("attachments = %#v, want %#v", attachments, wantAttachments)
	}
}

func TestCompileCanonicalInputRejectsUnmaterializedAndToolParts(t *testing.T) {
	for _, tc := range []struct {
		name string
		part domain.Part
	}{
		{name: "inline data", part: domain.Part{Type: domain.PartTypeInlineData, InlineData: &domain.InlineData{MIMEType: "image/png", Data: "AA=="}}},
		{name: "tool call", part: domain.Part{Type: domain.PartTypeToolCall, ToolCall: &domain.ToolCall{Name: "lookup"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := compileCanonicalInput([]domain.Message{{Role: domain.RoleUser, Parts: []domain.Part{tc.part}}})
			var buildErr *RequestBuildError
			if !errors.As(err, &buildErr) || buildErr.Code != domain.ErrorInvalidRequest {
				t.Fatalf("compileCanonicalInput() error = %#v, want invalid build error", err)
			}
		})
	}
}

func TestCompileCanonicalInputEncodesLinkedToolHistory(t *testing.T) {
	plan := testToolPlan(t)
	text, attachments, err := compileCanonicalInput([]domain.Message{
		{Role: domain.RoleAssistant, Parts: []domain.Part{{
			Type: domain.PartTypeToolCall,
			ToolCall: &domain.ToolCall{
				ID:        "call-1",
				Name:      "search_documents",
				Arguments: []byte(`{"query":"Gemini Web Runtime"}`),
			},
		}}},
		{Role: domain.RoleTool, Parts: []domain.Part{{
			Type: domain.PartTypeToolResult,
			ToolResult: &domain.ToolResult{
				ToolCallID: "call-1",
				Content:    []byte(`{"documents":["architecture.md"]}`),
			},
		}}},
	}, plan)
	if err != nil {
		t.Fatalf("compileCanonicalInput() error = %v", err)
	}
	if len(attachments) != 0 {
		t.Fatalf("tool history attachments = %#v", attachments)
	}
	for _, want := range []string{
		"<GWR_TOOL_HISTORY_CALL>",
		`{"id":"call-1","name":"search_documents","arguments":{"query":"Gemini Web Runtime"}}`,
		"<GWR_TOOL_HISTORY_RESULT>",
		`{"tool_call_id":"call-1","content":{"documents":["architecture.md"]}}`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("tool history transcript is missing %q: %q", want, text)
		}
	}
}

func TestCompileCanonicalInputRejectsUnlinkedToolResult(t *testing.T) {
	plan := testToolPlan(t)
	_, _, err := compileCanonicalInput([]domain.Message{{
		Role: domain.RoleTool,
		Parts: []domain.Part{{
			Type:       domain.PartTypeToolResult,
			ToolResult: &domain.ToolResult{ToolCallID: "missing", Content: []byte(`{"ok":true}`)},
		}},
	}}, plan)
	var buildErr *RequestBuildError
	if !errors.As(err, &buildErr) || buildErr.Code != domain.ErrorInvalidRequest {
		t.Fatalf("compileCanonicalInput() error = %#v, want invalid linked history error", err)
	}
}

func TestValidateConversationForBuildRequiresStickyAccountModelAndProfile(t *testing.T) {
	state := &domain.ConversationState{
		AccountID:      "primary",
		ConversationID: "conversation-1",
		ResponseID:     "response-1",
		ChoiceID:       "choice-1",
		ModelID:        "gemini-fixture",
		ProfileVersion: protocol.ProfileNameV1,
	}
	metadata, err := validateConversationForBuild(state, "primary", "gemini-fixture", protocol.ProfileNameV1)
	if err != nil {
		t.Fatalf("validateConversationForBuild() error = %v", err)
	}
	if metadata.ConversationID != "conversation-1" || metadata.ResponseID != "response-1" || metadata.ChoiceID != "choice-1" {
		t.Fatalf("conversation metadata = %#v", metadata)
	}

	for _, tc := range []struct {
		name   string
		mutate func(*domain.ConversationState)
	}{
		{name: "account", mutate: func(value *domain.ConversationState) { value.AccountID = "secondary" }},
		{name: "model", mutate: func(value *domain.ConversationState) { value.ModelID = "other-model" }},
		{name: "profile", mutate: func(value *domain.ConversationState) { value.ProfileVersion = "unknown-profile" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			copy := *state
			tc.mutate(&copy)
			_, err := validateConversationForBuild(&copy, "primary", "gemini-fixture", protocol.ProfileNameV1)
			var buildErr *RequestBuildError
			if !errors.As(err, &buildErr) || buildErr.Code != domain.ErrorConversationStateInvalid {
				t.Fatalf("validateConversationForBuild() error = %#v, want conversation state error", err)
			}
		})
	}
}
