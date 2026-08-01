package domain

import "time"

// ModelSelectorMode controls whether a model ID is exact or is resolved by an
// approved policy alias.
type ModelSelectorMode string

const (
	ModelSelectorExact  ModelSelectorMode = "exact"
	ModelSelectorPolicy ModelSelectorMode = "policy"
)

type ModelSelector struct {
	Mode  ModelSelectorMode `json:"mode"`
	Value string            `json:"value"`
}

// ResolvedModel is disclosed in responses and events so the backend can
// distinguish a policy request from the reverse-discovered model actually used.
type ResolvedModel struct {
	ID           string        `json:"id"`
	AccountID    string        `json:"account_id,omitempty"`
	DisplayName  string        `json:"display_name,omitempty"`
	Capabilities CapabilitySet `json:"capabilities,omitempty"`
}

type CapabilitySet struct {
	Text          bool `json:"text,omitempty"`
	ImageInput    bool `json:"image_input,omitempty"`
	ImageOutput   bool `json:"image_output,omitempty"`
	Reasoning     bool `json:"reasoning,omitempty"`
	Research      bool `json:"research,omitempty"`
	ToolEmulation bool `json:"tool_emulation,omitempty"`
}

// ModelRecord is an account-scoped, reverse-discovered model fact. It is not a
// static model table and must be refreshed from Gemini Web bootstrap/probe
// data by the models package.
type ModelRecord struct {
	ID           string        `json:"id"`
	DisplayName  string        `json:"display_name,omitempty"`
	AccountID    string        `json:"account_id"`
	Capabilities CapabilitySet `json:"capabilities,omitempty"`
	Entitled     bool          `json:"entitled"`
	Healthy      bool          `json:"healthy"`
	Source       string        `json:"source"`
	DiscoveredAt time.Time     `json:"discovered_at"`
	VerifiedAt   time.Time     `json:"verified_at,omitempty"`
}

func (m ModelRecord) Validate(field string) error {
	if m.ID == "" {
		return invalidRequest(field+".id", "is required")
	}
	if m.AccountID == "" {
		return invalidRequest(field+".account_id", "is required")
	}
	if m.Source == "" {
		return invalidRequest(field+".source", "is required")
	}
	if m.DiscoveredAt.IsZero() {
		return invalidRequest(field+".discovered_at", "is required")
	}
	return nil
}

func (s ModelSelector) Validate(field string) error {
	if s.Value == "" {
		return invalidRequest(field+".value", "is required")
	}
	switch s.Mode {
	case ModelSelectorExact:
		return nil
	case ModelSelectorPolicy:
		if !isKnownPolicyAlias(s.Value) {
			return invalidRequest(field+".value", "unknown policy alias")
		}
		return nil
	default:
		return invalidRequest(field+".mode", "must be exact or policy")
	}
}

func (m ResolvedModel) Validate(field string) error {
	if m.ID == "" {
		return invalidRequest(field+".id", "is required")
	}
	return nil
}

func isKnownPolicyAlias(value string) bool {
	switch value {
	case "auto", "fast", "balanced", "thinking", "image", "research":
		return true
	default:
		return false
	}
}
