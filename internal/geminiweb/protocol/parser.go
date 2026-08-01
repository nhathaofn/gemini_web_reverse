// Package protocol isolates Gemini Web private-protocol parsing from the
// canonical domain. It contains no HTTP client and no provider selection.
package protocol

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
)

// BootstrapData contains private Gemini Web session metadata discovered from a
// bootstrap response. It must not be serialized outside geminiweb.
type BootstrapData struct {
	XSRFToken  string
	BuildLabel string
	SessionID  string
	PushID     string
	Language   string
	ModelIDs   []string
}

// BootstrapParseError does not contain page content, a token, or a matched
// value because bootstrap failures can be surfaced in logs and health state.
type BootstrapParseError struct {
	Field string
}

func (e *BootstrapParseError) Error() string {
	return "Gemini Web bootstrap is missing or malformed: " + e.Field
}

var modelIDPattern = regexp.MustCompile(`\bgemini-[A-Za-z0-9][A-Za-z0-9._-]*\b`)

// ParseBootstrap extracts only fields verified by the active bootstrap
// protocol. It has no default build label, session ID, push ID, language, or
// model. Missing required security/routing fields fail explicitly rather than
// producing an invented request.
func ParseBootstrap(body []byte) (BootstrapData, error) {
	return ParseBootstrapWithProfile(body, Current())
}

// ParseBootstrapWithProfile is intentionally useful only to profile
// regression tests. Production always calls ParseBootstrap and therefore uses
// the one immutable Current profile.
func ParseBootstrapWithProfile(body []byte, profile ProtocolProfile) (BootstrapData, error) {
	if profile == nil {
		return BootstrapData{}, &BootstrapParseError{Field: "profile"}
	}
	if err := profile.Validate(); err != nil {
		return BootstrapData{}, &BootstrapParseError{Field: "profile"}
	}
	return profile.DecodeBootstrap(body)
}

func decodeBootstrapWithFields(body []byte, fields BootstrapFields) (BootstrapData, error) {
	text := string(body)
	xsrf, found := extractBootstrapValue(text, bootstrapFieldPatterns(fields.XSRF))
	if !found || xsrf == "" {
		return BootstrapData{}, &BootstrapParseError{Field: fields.XSRF}
	}
	buildLabel, found := extractBootstrapValue(text, bootstrapFieldPatterns(fields.BuildLabel))
	if !found || buildLabel == "" {
		return BootstrapData{}, &BootstrapParseError{Field: fields.BuildLabel}
	}
	sessionID, _ := extractBootstrapValue(text, bootstrapFieldPatterns(fields.SessionID))
	pushID, _ := extractBootstrapValue(text, bootstrapFieldPatterns(fields.PushID))
	language, _ := extractBootstrapValue(text, bootstrapFieldPatterns(fields.Language))
	return BootstrapData{
		XSRFToken:  xsrf,
		BuildLabel: buildLabel,
		SessionID:  sessionID,
		PushID:     pushID,
		Language:   language,
		ModelIDs:   extractModelIDs(text),
	}, nil
}

func bootstrapFieldPatterns(field string) []*regexp.Regexp {
	escaped := regexp.QuoteMeta(field)
	return []*regexp.Regexp{
		regexp.MustCompile(`"` + escaped + `"\s*:\s*"((?:\\.|[^"\\])*)"`),
		regexp.MustCompile(`\[\s*"` + escaped + `"\s*,\s*"((?:\\.|[^"\\])*)"\s*\]`),
	}
}

func extractBootstrapValue(text string, patterns []*regexp.Regexp) (string, bool) {
	for _, pattern := range patterns {
		matches := pattern.FindStringSubmatch(text)
		if len(matches) != 2 {
			continue
		}
		value, err := strconv.Unquote(`"` + matches[1] + `"`)
		if err != nil {
			continue
		}
		return value, true
	}
	return "", false
}

func extractModelIDs(text string) []string {
	unique := make(map[string]struct{})
	for _, modelID := range modelIDPattern.FindAllString(text, -1) {
		unique[modelID] = struct{}{}
	}
	modelIDs := make([]string, 0, len(unique))
	for modelID := range unique {
		modelIDs = append(modelIDs, modelID)
	}
	// Preserve no upstream HTML order as an implicit routing priority.
	sort.Strings(modelIDs)
	return modelIDs
}

// ValidateBootstrapData is used by profile/session code when a fixture or a
// newly parsed bootstrap record must be checked without exposing its values.
func ValidateBootstrapData(data BootstrapData) error {
	fields := Current().BootstrapFields()
	if data.XSRFToken == "" {
		return &BootstrapParseError{Field: fields.XSRF}
	}
	if data.BuildLabel == "" {
		return &BootstrapParseError{Field: fields.BuildLabel}
	}
	for _, modelID := range data.ModelIDs {
		if !modelIDPattern.MatchString(modelID) {
			return fmt.Errorf("Gemini Web bootstrap model ID is malformed")
		}
	}
	return nil
}
