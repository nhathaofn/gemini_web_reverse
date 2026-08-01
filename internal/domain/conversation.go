package domain

// ConversationState is the small upstream-continuation state returned to and
// supplied by the backend. The runtime never owns the full chat history.
type ConversationState struct {
	AccountID      string `json:"account_id"`
	ConversationID string `json:"conversation_id"`
	// ResponseID is emitted only when the active reverse decoder has verified
	// an upstream response identifier. Empty means unavailable and is omitted;
	// it must never be replaced with a runtime-generated identifier.
	ResponseID     string `json:"response_id,omitempty"`
	ChoiceID       string `json:"choice_id,omitempty"`
	ModelID        string `json:"model_id,omitempty"`
	ProfileVersion string `json:"profile_version,omitempty"`
}

func (s ConversationState) Validate(field string) error {
	if s.AccountID == "" {
		return invalidRequest(field+".account_id", "is required")
	}
	if s.ConversationID == "" {
		return invalidRequest(field+".conversation_id", "is required")
	}
	return nil
}
