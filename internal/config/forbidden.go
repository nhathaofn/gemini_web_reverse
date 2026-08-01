package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
)

const (
	ErrEngineNotAllowed   = "engine_not_allowed"
	ErrForbiddenConfigKey = "forbidden_config_key"
	ErrInvalidConfig      = "invalid_config"
	ErrInvalidAccount     = "invalid_account_config"
)

var forbiddenConfigKeys = map[string]struct{}{
	"gemini_api_key":     {},
	"google_api_key":     {},
	"vertex_project":     {},
	"vertex_location":    {},
	"openai_api_key":     {},
	"anthropic_api_key":  {},
	"provider":           {},
	"browser_executable": {},
}

// ValidationError contains only a safe code and field name. It never includes
// a rejected configuration value, which could be a secret.
type ValidationError struct {
	Code string
	Key  string
	Err  error
}

func (e *ValidationError) Error() string {
	switch {
	case e.Key != "":
		return fmt.Sprintf("configuration rejected: %s (%s)", e.Code, e.Key)
	case e.Err != nil:
		return fmt.Sprintf("configuration rejected: %s", e.Code)
	default:
		return fmt.Sprintf("configuration rejected: %s", e.Code)
	}
}

func (e *ValidationError) Unwrap() error {
	return e.Err
}

// ForbiddenConfigKeys returns a sorted copy so callers cannot mutate the
// policy used by validation.
func ForbiddenConfigKeys() []string {
	keys := make([]string, 0, len(forbiddenConfigKeys))
	for key := range forbiddenConfigKeys {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// validateRawConfig checks every object key before typed decoding. This catches
// prohibited keys even if they are nested in an otherwise unknown object.
func validateRawConfig(data []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()

	var value any
	if err := decoder.Decode(&value); err != nil {
		return &ValidationError{Code: ErrInvalidConfig, Err: err}
	}
	if _, err := ensureEndOfJSON(decoder); err != nil {
		return &ValidationError{Code: ErrInvalidConfig, Err: err}
	}
	if _, ok := value.(map[string]any); !ok {
		return &ValidationError{Code: ErrInvalidConfig, Err: fmt.Errorf("root must be an object")}
	}

	if key := firstForbiddenKey(value); key != "" {
		return &ValidationError{Code: ErrForbiddenConfigKey, Key: key}
	}
	return nil
}

func ensureEndOfJSON(decoder *json.Decoder) (bool, error) {
	var extra any
	err := decoder.Decode(&extra)
	if err == io.EOF {
		return true, nil
	}
	if err == nil {
		return false, fmt.Errorf("multiple JSON values are not allowed")
	}
	return false, err
}

func firstForbiddenKey(value any) string {
	switch node := value.(type) {
	case map[string]any:
		keys := make([]string, 0, len(node))
		for key := range node {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			normalized := strings.ToLower(strings.TrimSpace(key))
			if _, forbidden := forbiddenConfigKeys[normalized]; forbidden {
				return normalized
			}
			if nested := firstForbiddenKey(node[key]); nested != "" {
				return nested
			}
		}
	case []any:
		for _, item := range node {
			if nested := firstForbiddenKey(item); nested != "" {
				return nested
			}
		}
	}
	return ""
}
