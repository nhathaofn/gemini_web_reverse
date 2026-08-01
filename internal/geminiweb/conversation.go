package geminiweb

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"gemini-web-runtime/internal/domain"
	"gemini-web-runtime/internal/geminiweb/protocol"
)

// RequestBuildError is deliberately safe to expose through the canonical
// error mapper. It identifies a contract field and stable code but never
// retains an input part, an upstream payload, or private session values.
type RequestBuildError struct {
	Code   domain.ErrorCode
	Field  string
	Reason string
}

func (e *RequestBuildError) Error() string {
	if e == nil {
		return "Gemini Web request build failed"
	}
	if e.Field == "" {
		return "Gemini Web request build failed: " + string(e.Code)
	}
	return fmt.Sprintf("Gemini Web request build failed: %s (%s)", e.Code, e.Field)
}

func requestBuildError(code domain.ErrorCode, field, reason string) error {
	return &RequestBuildError{Code: code, Field: field, Reason: reason}
}

// validateConversationForBuild enforces the canonical continuation invariant
// before private metadata is constructed. A continuation can never migrate to
// a different account, model, or protocol profile.
func validateConversationForBuild(conversation *domain.ConversationState, accountID, modelID, profileName string) (protocol.ConversationMetadata, error) {
	if conversation == nil {
		return protocol.ConversationMetadata{}, nil
	}
	if err := conversation.Validate("conversation"); err != nil {
		return protocol.ConversationMetadata{}, requestBuildError(domain.ErrorConversationStateInvalid, "conversation", "is invalid")
	}
	if conversation.AccountID != accountID {
		return protocol.ConversationMetadata{}, requestBuildError(domain.ErrorConversationStateInvalid, "conversation.account_id", "does not match the selected account")
	}
	if conversation.ModelID != "" && conversation.ModelID != modelID {
		return protocol.ConversationMetadata{}, requestBuildError(domain.ErrorConversationStateInvalid, "conversation.model_id", "does not match the resolved model")
	}
	if conversation.ProfileVersion != "" && conversation.ProfileVersion != profileName {
		return protocol.ConversationMetadata{}, requestBuildError(domain.ErrorConversationStateInvalid, "conversation.profile_version", "does not match the active protocol profile")
	}
	return protocol.ConversationMetadata{
		ConversationID: conversation.ConversationID,
		ResponseID:     conversation.ResponseID,
		ChoiceID:       conversation.ChoiceID,
	}, nil
}

// compileCanonicalInput preserves canonical roles in a deterministic textual
// transcript because the reviewed v1 private request form carries one prompt
// field rather than a native multi-role message list. The delimiters are
// application-level text, not guessed private protocol fields. Attachment
// references are kept separately and inserted only by the profile-owned v1
// message builder.
func compileCanonicalInput(input []domain.Message, plans ...*ToolRequestPlan) (string, []protocol.AttachmentReference, error) {
	if len(input) == 0 {
		return "", nil, requestBuildError(domain.ErrorInvalidRequest, "input", "must contain at least one message")
	}
	toolPlan, err := singleToolRequestPlan(plans)
	if err != nil {
		return "", nil, err
	}

	var transcript strings.Builder
	attachments := make([]protocol.AttachmentReference, 0)
	textPartCount := 0
	historyPartCount := 0
	historicalCalls := make(map[string]struct{})
	historicalResults := make(map[string]struct{})
	for messageIndex, message := range input {
		if err := message.Validate(fmt.Sprintf("input[%d]", messageIndex)); err != nil {
			return "", nil, requestBuildError(domain.ErrorInvalidRequest, fmt.Sprintf("input[%d]", messageIndex), "is invalid")
		}
		if messageIndex > 0 {
			transcript.WriteString("\n\n")
		}
		transcript.WriteString("<runtime-role:")
		transcript.WriteString(string(message.Role))
		transcript.WriteString(">\n")

		messageTextPartCount := 0
		for partIndex, part := range message.Parts {
			field := fmt.Sprintf("input[%d].parts[%d]", messageIndex, partIndex)
			switch part.Type {
			case domain.PartTypeText:
				if messageTextPartCount > 0 {
					transcript.WriteString("\n")
				}
				transcript.WriteString(part.Text)
				messageTextPartCount++
				textPartCount++
			case domain.PartTypeFileRef:
				attachments = append(attachments, protocol.AttachmentReference{
					ID:   strings.TrimSpace(part.FileRef.ID),
					Name: strings.TrimSpace(part.FileRef.Name),
				})
			case domain.PartTypeInlineData:
				return "", nil, requestBuildError(domain.ErrorInvalidRequest, field+".inline_data", "requires the internal upload flow")
			case domain.PartTypeToolCall:
				if toolPlan == nil || !toolPlan.Enabled() || message.Role != domain.RoleAssistant {
					return "", nil, requestBuildError(domain.ErrorInvalidRequest, field, "requires the explicit tool-emulation flow")
				}
				encoded, err := encodeHistoricalToolCall(part.ToolCall, toolPlan)
				if err != nil {
					return "", nil, err
				}
				if part.ToolCall.ID != "" {
					if _, found := historicalCalls[part.ToolCall.ID]; found {
						return "", nil, requestBuildError(domain.ErrorInvalidRequest, field+".tool_call.id", "must be unique in tool history")
					}
					historicalCalls[part.ToolCall.ID] = struct{}{}
				}
				if messageTextPartCount > 0 {
					transcript.WriteString("\n")
				}
				transcript.WriteString("<GWR_TOOL_HISTORY_CALL>\n")
				transcript.WriteString(encoded)
				transcript.WriteString("\n</GWR_TOOL_HISTORY_CALL>")
				historyPartCount++
			case domain.PartTypeToolResult:
				if toolPlan == nil || !toolPlan.Enabled() || message.Role != domain.RoleTool {
					return "", nil, requestBuildError(domain.ErrorInvalidRequest, field, "requires the explicit tool-emulation flow")
				}
				callID := part.ToolResult.ToolCallID
				if _, found := historicalCalls[callID]; !found {
					return "", nil, requestBuildError(domain.ErrorInvalidRequest, field+".tool_result.tool_call_id", "does not reference an earlier assistant tool call")
				}
				if _, found := historicalResults[callID]; found {
					return "", nil, requestBuildError(domain.ErrorInvalidRequest, field+".tool_result.tool_call_id", "already has a result in this history")
				}
				encoded, err := encodeHistoricalToolResult(part.ToolResult)
				if err != nil {
					return "", nil, err
				}
				historicalResults[callID] = struct{}{}
				if messageTextPartCount > 0 {
					transcript.WriteString("\n")
				}
				transcript.WriteString("<GWR_TOOL_HISTORY_RESULT>\n")
				transcript.WriteString(encoded)
				transcript.WriteString("\n</GWR_TOOL_HISTORY_RESULT>")
				historyPartCount++
			default:
				return "", nil, requestBuildError(domain.ErrorInvalidRequest, field+".type", "is not supported by the active protocol profile")
			}
		}
	}
	if textPartCount == 0 && historyPartCount == 0 {
		return "", nil, requestBuildError(domain.ErrorInvalidRequest, "input", "must include text for the reviewed Gemini Web request form")
	}
	return transcript.String(), attachments, nil
}

func encodeHistoricalToolCall(call *domain.ToolCall, plan *ToolRequestPlan) (string, error) {
	if call == nil || call.Name == "" {
		return "", requestBuildError(domain.ErrorInvalidRequest, "tool_call", "is invalid")
	}
	arguments, err := (ToolArgumentsValidator{plan: plan}).Validate(call.Name, call.Arguments)
	if err != nil {
		return "", requestBuildError(domain.ErrorInvalidRequest, "tool_call.arguments", "does not match a declared tool schema")
	}
	encoded, err := json.Marshal(struct {
		ID        string          `json:"id,omitempty"`
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}{ID: call.ID, Name: call.Name, Arguments: arguments})
	if err != nil {
		return "", requestBuildError(domain.ErrorInternal, "tool_call", "could not encode historical call")
	}
	return string(encoded), nil
}

func encodeHistoricalToolResult(result *domain.ToolResult) (string, error) {
	if result == nil || result.ToolCallID == "" {
		return "", requestBuildError(domain.ErrorInvalidRequest, "tool_result", "is invalid")
	}
	content := json.RawMessage("null")
	if len(result.Content) > 0 {
		var compact bytes.Buffer
		if err := json.Compact(&compact, result.Content); err != nil {
			return "", requestBuildError(domain.ErrorInvalidRequest, "tool_result.content", "must be valid JSON")
		}
		content = append(json.RawMessage(nil), compact.Bytes()...)
	}
	encoded, err := json.Marshal(struct {
		ToolCallID string          `json:"tool_call_id"`
		Content    json.RawMessage `json:"content"`
	}{ToolCallID: result.ToolCallID, Content: content})
	if err != nil {
		return "", requestBuildError(domain.ErrorInternal, "tool_result", "could not encode historical result")
	}
	return string(encoded), nil
}
