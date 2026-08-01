package domain

import "strconv"

// Engine is intentionally a one-value type. The internal runtime contract
// cannot expose a provider-selection field.
type Engine string

const EngineGeminiWebReverse Engine = "gemini_web_reverse"

// GenerateResponse is returned by the future non-stream internal endpoint.
type GenerateResponse struct {
	RequestID         string             `json:"request_id"`
	Engine            Engine             `json:"engine"`
	ResolvedAccountID string             `json:"resolved_account_id"`
	RequestedModel    string             `json:"requested_model"`
	ResolvedModel     string             `json:"resolved_model"`
	Output            []Part             `json:"output"`
	Conversation      *ConversationState `json:"conversation"`
	Usage             *Usage             `json:"usage"`
}

type Usage struct {
	InputTokens  *int64 `json:"input_tokens"`
	OutputTokens *int64 `json:"output_tokens"`
	Estimated    bool   `json:"estimated"`
}

// Media is emitted when a response contains generated media. Source and size
// are explicit to support later host-validation and audit requirements.
type Media struct {
	URI       string `json:"uri,omitempty"`
	Base64    string `json:"base64,omitempty"`
	MIMEType  string `json:"mime_type"`
	SizeBytes int64  `json:"size_bytes"`
	Source    string `json:"source"`
}

func NewGenerateResponse(requestID string) GenerateResponse {
	return GenerateResponse{
		RequestID: requestID,
		Engine:    EngineGeminiWebReverse,
	}
}

func (r GenerateResponse) Validate() error {
	if r.RequestID == "" {
		return invalidRequest("request_id", "is required")
	}
	if r.Engine != EngineGeminiWebReverse {
		return invalidRequest("engine", "must be gemini_web_reverse")
	}
	if r.ResolvedAccountID == "" {
		return invalidRequest("resolved_account_id", "is required")
	}
	if r.RequestedModel == "" || r.ResolvedModel == "" {
		return invalidRequest("resolved_model", "requested_model and resolved_model are required")
	}
	for index, part := range r.Output {
		if err := part.Validate("output[" + strconv.Itoa(index) + "]"); err != nil {
			return err
		}
	}
	if r.Conversation != nil {
		if err := r.Conversation.Validate("conversation"); err != nil {
			return err
		}
	}
	return nil
}
