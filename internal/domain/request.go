package domain

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
)

// AccountPolicyMode determines account selection without exposing any
// credential material to the inference request.
type AccountPolicyMode string

const (
	AccountPolicyAuto  AccountPolicyMode = "auto"
	AccountPolicyExact AccountPolicyMode = "exact"
)

type AccountPolicy struct {
	Mode      AccountPolicyMode `json:"mode"`
	AccountID string            `json:"account_id,omitempty"`
}

type GenerateOptions struct {
	Stream            bool     `json:"stream"`
	ReasoningEffort   string   `json:"reasoning_effort,omitempty"`
	ImageOutput       bool     `json:"image_output"`
	Temperature       *float64 `json:"temperature,omitempty"`
	MaxOutputTokens   *int     `json:"max_output_tokens,omitempty"`
	AllowEmulatedTool bool     `json:"allow_emulated_tool,omitempty"`
}

// GenerateRequest is the only canonical inference input. It intentionally has
// no engine, provider, cookie, token, or upstream-protocol field.
type GenerateRequest struct {
	RequestID      string             `json:"request_id"`
	AccountPolicy  AccountPolicy      `json:"account"`
	ModelSelector  ModelSelector      `json:"model"`
	Input          []Message          `json:"input"`
	Options        GenerateOptions    `json:"options"`
	Tools          []ToolDefinition   `json:"tools,omitempty"`
	Conversation   *ConversationState `json:"conversation"`
	Metadata       map[string]string  `json:"metadata,omitempty"`
	toolsSpecified bool
}

// RequestValidationError is safe to return to the internal API: it identifies
// the bad field without copying its supplied value.
type RequestValidationError struct {
	Field  string
	Reason string
}

func (e *RequestValidationError) Error() string {
	if e.Field == "" {
		return "invalid request"
	}
	return fmt.Sprintf("invalid request field %s: %s", e.Field, e.Reason)
}

func invalidRequest(field, reason string) error {
	return &RequestValidationError{Field: field, Reason: reason}
}

func (p AccountPolicy) Validate(field string) error {
	switch p.Mode {
	case AccountPolicyAuto:
		if p.AccountID != "" {
			return invalidRequest(field+".account_id", "must be empty when mode is auto")
		}
	case AccountPolicyExact:
		if p.AccountID == "" {
			return invalidRequest(field+".account_id", "is required when mode is exact")
		}
	default:
		return invalidRequest(field+".mode", "must be auto or exact")
	}
	return nil
}

// Validate checks the canonical contract before a future runtime service can
// select an account or construct a reverse request.
func (r GenerateRequest) Validate() error {
	if r.RequestID == "" {
		return invalidRequest("request_id", "is required")
	}
	if err := r.AccountPolicy.Validate("account"); err != nil {
		return err
	}
	if err := r.ModelSelector.Validate("model"); err != nil {
		return err
	}
	if len(r.Input) == 0 {
		return invalidRequest("input", "must contain at least one message")
	}
	for index, message := range r.Input {
		if err := message.Validate(fmt.Sprintf("input[%d]", index)); err != nil {
			return err
		}
	}
	if r.Conversation != nil {
		if err := r.Conversation.Validate("conversation"); err != nil {
			return err
		}
	}
	if r.TemperatureOutOfRange() {
		return invalidRequest("options.temperature", "must be between 0 and 2")
	}
	if r.Options.MaxOutputTokens != nil && *r.Options.MaxOutputTokens <= 0 {
		return invalidRequest("options.max_output_tokens", "must be positive")
	}
	if r.Tools != nil || r.toolsSpecified {
		if !r.Options.AllowEmulatedTool {
			return invalidRequest("options.allow_emulated_tool", "must be true when tools are supplied")
		}
		if err := validateToolDefinitions(r.Tools); err != nil {
			return err
		}
	}
	if key := forbiddenMetadataKey(r.Metadata); key != "" {
		return invalidRequest("metadata."+key, "credential-like metadata is not allowed")
	}
	return nil
}

func (r GenerateRequest) TemperatureOutOfRange() bool {
	return r.Options.Temperature != nil && (*r.Options.Temperature < 0 || *r.Options.Temperature > 2)
}

// forbiddenInferenceMetadataMarkers are intentionally matched as normalized
// key fragments rather than only as whole keys. Metadata is an extensible
// backend map, so a key such as "cookie_header" or "authorizationToken" must
// not become a bypass around the canonical credential boundary.
var forbiddenInferenceMetadataMarkers = []string{
	"authorization",
	"cookie",
	"credential",
	"sapisid",
	"session",
	"token",
	"xsrf",
}

func forbiddenMetadataKey(metadata map[string]string) string {
	keys := make([]string, 0, len(metadata))
	for key := range metadata {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		normalized := strings.ToLower(strings.TrimSpace(key))
		for _, marker := range forbiddenInferenceMetadataMarkers {
			if strings.Contains(normalized, marker) {
				return normalized
			}
		}
	}
	return ""
}

// DecodeGenerateRequest rejects unknown JSON fields before validation. Future
// HTTP routes must use this function instead of json.Unmarshal directly.
func DecodeGenerateRequest(data []byte) (GenerateRequest, error) {
	toolsSpecified, err := validateRequiredGenerateRequestFields(data)
	if err != nil {
		return GenerateRequest{}, err
	}

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()

	var request GenerateRequest
	if err := decoder.Decode(&request); err != nil {
		return GenerateRequest{}, invalidRequest("", err.Error())
	}
	request.toolsSpecified = toolsSpecified
	if err := ensureSingleJSONValue(decoder); err != nil {
		return GenerateRequest{}, invalidRequest("", err.Error())
	}
	if err := request.Validate(); err != nil {
		return GenerateRequest{}, err
	}
	return request, nil
}

func validateRequiredGenerateRequestFields(data []byte) (bool, error) {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(data, &root); err != nil {
		return false, invalidRequest("", "must be a JSON object")
	}
	if err := requireJSONFields(root, "", "request_id", "account", "model", "input", "options", "conversation"); err != nil {
		return false, err
	}

	var options map[string]json.RawMessage
	if err := json.Unmarshal(root["options"], &options); err != nil {
		return false, invalidRequest("options", "must be an object")
	}
	if err := requireJSONFields(options, "options", "stream", "image_output"); err != nil {
		return false, err
	}
	tools, supplied := root["tools"]
	if supplied && bytes.Equal(bytes.TrimSpace(tools), []byte("null")) {
		return false, invalidRequest("tools", "must be an array")
	}
	return supplied, nil
}

func requireJSONFields(object map[string]json.RawMessage, prefix string, required ...string) error {
	for _, field := range required {
		if _, found := object[field]; !found {
			if prefix == "" {
				return invalidRequest(field, "is required")
			}
			return invalidRequest(prefix+"."+field, "is required")
		}
	}
	return nil
}

func ensureSingleJSONValue(decoder *json.Decoder) error {
	var extra any
	err := decoder.Decode(&extra)
	if err == io.EOF {
		return nil
	}
	if err == nil {
		return fmt.Errorf("multiple JSON values are not allowed")
	}
	return err
}
