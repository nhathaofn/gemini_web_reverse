// Package domain contains the provider-neutral internal contract. It is not a
// provider abstraction: every runtime response reports the same fixed engine.
package domain

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"unicode"
)

// Role identifies the author of a canonical message.
type Role string

const (
	RoleSystem    Role = "system"
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
	RoleTool      Role = "tool"
)

// PartType identifies the one payload carried by a Part.
type PartType string

const (
	PartTypeText       PartType = "text"
	PartTypeInlineData PartType = "inline_data"
	PartTypeFileRef    PartType = "file_ref"
	PartTypeToolCall   PartType = "tool_call"
	PartTypeToolResult PartType = "tool_result"
)

// Message is one canonical input or output message.
type Message struct {
	Role  Role   `json:"role"`
	Parts []Part `json:"parts"`
}

// Part is an explicitly typed content item. Exactly the payload matching Type
// may be set, which prevents ambiguous content conversion later in the
// reverse-only transport.
type Part struct {
	Type       PartType    `json:"type"`
	Text       string      `json:"text,omitempty"`
	InlineData *InlineData `json:"inline_data,omitempty"`
	FileRef    *FileRef    `json:"file_ref,omitempty"`
	ToolCall   *ToolCall   `json:"tool_call,omitempty"`
	ToolResult *ToolResult `json:"tool_result,omitempty"`
}

type InlineData struct {
	MIMEType string `json:"mime_type"`
	Data     string `json:"data"`
}

// FileRef is an internal materialized-file reference. It deliberately has no
// remote URL field; remote fetches are a later, explicitly guarded feature.
type FileRef struct {
	ID       string `json:"id"`
	Name     string `json:"name,omitempty"`
	MIMEType string `json:"mime_type"`
}

type ToolCall struct {
	ID        string          `json:"id,omitempty"`
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments,omitempty"`
}

type ToolResult struct {
	ToolCallID string          `json:"tool_call_id"`
	Content    json.RawMessage `json:"content,omitempty"`
}

func (m Message) Validate(field string) error {
	if !isKnownRole(m.Role) {
		return invalidRequest(field+".role", "unknown role")
	}
	if len(m.Parts) == 0 {
		return invalidRequest(field+".parts", "must contain at least one part")
	}
	for index, part := range m.Parts {
		if err := part.Validate(fmt.Sprintf("%s.parts[%d]", field, index)); err != nil {
			return err
		}
	}
	return nil
}

func (p Part) Validate(field string) error {
	switch p.Type {
	case PartTypeText:
		if p.Text == "" {
			return invalidRequest(field+".text", "must not be empty for a text part")
		}
		if p.InlineData != nil || p.FileRef != nil || p.ToolCall != nil || p.ToolResult != nil {
			return invalidRequest(field, "text part contains a mismatched payload")
		}
	case PartTypeInlineData:
		if p.InlineData == nil {
			return invalidRequest(field+".inline_data", "is required")
		}
		if p.InlineData.MIMEType == "" || p.InlineData.Data == "" {
			return invalidRequest(field+".inline_data", "mime_type and data are required")
		}
		if p.Text != "" || p.FileRef != nil || p.ToolCall != nil || p.ToolResult != nil {
			return invalidRequest(field, "inline_data part contains a mismatched payload")
		}
	case PartTypeFileRef:
		if p.FileRef == nil {
			return invalidRequest(field+".file_ref", "is required")
		}
		if p.FileRef.ID == "" || p.FileRef.MIMEType == "" {
			return invalidRequest(field+".file_ref", "id and mime_type are required")
		}
		if !safeFileReferenceName(p.FileRef.Name) {
			return invalidRequest(field+".file_ref.name", "must be a safe bounded filename")
		}
		if p.Text != "" || p.InlineData != nil || p.ToolCall != nil || p.ToolResult != nil {
			return invalidRequest(field, "file_ref part contains a mismatched payload")
		}
	case PartTypeToolCall:
		if p.ToolCall == nil {
			return invalidRequest(field+".tool_call", "is required")
		}
		if p.ToolCall.Name == "" {
			return invalidRequest(field+".tool_call.name", "is required")
		}
		if err := validateOptionalJSON(p.ToolCall.Arguments, field+".tool_call.arguments"); err != nil {
			return err
		}
		if p.Text != "" || p.InlineData != nil || p.FileRef != nil || p.ToolResult != nil {
			return invalidRequest(field, "tool_call part contains a mismatched payload")
		}
	case PartTypeToolResult:
		if p.ToolResult == nil {
			return invalidRequest(field+".tool_result", "is required")
		}
		if p.ToolResult.ToolCallID == "" {
			return invalidRequest(field+".tool_result.tool_call_id", "is required")
		}
		if err := validateOptionalJSON(p.ToolResult.Content, field+".tool_result.content"); err != nil {
			return err
		}
		if p.Text != "" || p.InlineData != nil || p.FileRef != nil || p.ToolCall != nil {
			return invalidRequest(field, "tool_result part contains a mismatched payload")
		}
	default:
		return invalidRequest(field+".type", "unknown part type")
	}
	return nil
}

// safeFileReferenceName makes the optional display name safe before the
// reverse profile serializes it. MIME and file identity never derive from this
// untrusted value; it is only an opaque bounded presentation label.
func safeFileReferenceName(value string) bool {
	if value == "" {
		return true
	}
	if value != strings.TrimSpace(value) || len(value) > 128 || value == "." || value == ".." {
		return false
	}
	for _, character := range value {
		if unicode.IsControl(character) || character == '/' || character == '\\' {
			return false
		}
	}
	return true
}

func isKnownRole(role Role) bool {
	switch role {
	case RoleSystem, RoleUser, RoleAssistant, RoleTool:
		return true
	default:
		return false
	}
}

func validateOptionalJSON(raw json.RawMessage, field string) error {
	if len(raw) == 0 {
		return nil
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	var value any
	if err := decoder.Decode(&value); err != nil {
		return invalidRequest(field, "must be valid JSON")
	}
	var extra any
	err := decoder.Decode(&extra)
	switch err {
	case io.EOF:
		return nil
	case nil:
		return invalidRequest(field, "must contain one JSON value")
	default:
		return invalidRequest(field, "must be valid JSON")
	}
}
