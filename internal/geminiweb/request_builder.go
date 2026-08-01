package geminiweb

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"gemini-web-runtime/internal/domain"
	"gemini-web-runtime/internal/geminiweb/protocol"
)

// GenerateBuildInput is an internal, already-selected generation input. The
// runtime supplies an account and exact reverse-discovered model before it
// reaches this boundary; it cannot inject a cookie or a provider choice.
type GenerateBuildInput struct {
	Request       domain.GenerateRequest
	AccountID     string
	ResolvedModel domain.ResolvedModel
	Session       *SessionSnapshot
	AuthUser      string
	ToolPlan      *ToolRequestPlan
}

// BuiltGenerateRequest keeps only the direct reverse request and opaque
// request/profile identifiers needed by the concrete Gemini Web provider.
type BuiltGenerateRequest struct {
	Request           ReverseRequest
	UpstreamRequestID string
	ProfileVersion    string
}

// BuildGenerateReverseRequest converts the canonical request to the one
// reviewed Gemini Web v1 request shape. It fails closed for canonical options
// lacking stable profile evidence; no option is silently ignored or encoded
// through an invented private field.
func BuildGenerateReverseRequest(input GenerateBuildInput) (BuiltGenerateRequest, error) {
	if err := input.Request.Validate(); err != nil {
		return BuiltGenerateRequest{}, requestBuildError(domain.ErrorInvalidRequest, "request", "is invalid")
	}
	accountID := strings.TrimSpace(input.AccountID)
	if accountID == "" {
		return BuiltGenerateRequest{}, requestBuildError(domain.ErrorAccountUnavailable, "account", "is required")
	}
	if input.ResolvedModel.ID == "" {
		return BuiltGenerateRequest{}, requestBuildError(domain.ErrorModelNotAvailable, "resolved_model", "is required")
	}
	if input.ResolvedModel.AccountID == "" || input.ResolvedModel.AccountID != accountID {
		return BuiltGenerateRequest{}, requestBuildError(domain.ErrorModelNotAvailable, "resolved_model.account_id", "does not match the selected account")
	}
	if input.Session == nil || input.Session.AccountID() != accountID {
		return BuiltGenerateRequest{}, requestBuildError(domain.ErrorSessionRefreshFailed, "session", "does not match the selected account")
	}
	if input.Session.xsrfTokenValue() == "" || input.Session.buildLabelValue() == "" {
		return BuiltGenerateRequest{}, requestBuildError(domain.ErrorSessionRefreshFailed, "session", "is missing required reverse fields")
	}
	if input.AuthUser != "" {
		if err := validateTransportAuthUser(input.AuthUser); err != nil {
			return BuiltGenerateRequest{}, requestBuildError(domain.ErrorInvalidRequest, "account.auth_user", "is invalid")
		}
	}

	profile := protocol.Current()
	if profile == nil || profile.Validate() != nil {
		return BuiltGenerateRequest{}, requestBuildError(domain.ErrorUpstreamProtocolChanged, "protocol", "profile validation failed")
	}
	if err := ValidateGenerateOptionsForProfile(input.Request.Options); err != nil {
		return BuiltGenerateRequest{}, err
	}
	if len(input.Request.Tools) > 0 && input.ToolPlan == nil {
		return BuiltGenerateRequest{}, requestBuildError(domain.ErrorInvalidRequest, "tools", "requires the explicit tool-emulation flow")
	}
	if input.ToolPlan != nil && !input.ToolPlan.matchesRequest(input.Request) {
		return BuiltGenerateRequest{}, requestBuildError(domain.ErrorInvalidRequest, "tools", "does not match the request-scoped tool plan")
	}
	conversation, err := validateConversationForBuild(input.Request.Conversation, accountID, input.ResolvedModel.ID, profile.Name())
	if err != nil {
		return BuiltGenerateRequest{}, err
	}
	text, attachments, err := compileCanonicalInput(input.Request.Input, input.ToolPlan)
	if err != nil {
		return BuiltGenerateRequest{}, err
	}
	if input.ToolPlan != nil {
		text, err = input.ToolPlan.EncodePrompt(text)
		if err != nil {
			return BuiltGenerateRequest{}, err
		}
	}
	upstreamRequestID, err := newGenerateRequestID()
	if err != nil {
		return BuiltGenerateRequest{}, requestBuildError(domain.ErrorInternal, "request_id", "could not allocate private request identifier")
	}

	payload := profile.NewGeneratePayloadTemplate()
	message, err := profile.NewMessageContent(text, attachments)
	if err != nil {
		return BuiltGenerateRequest{}, requestBuildError(domain.ErrorInvalidRequest, "input", "cannot be represented by the active protocol profile")
	}
	payload[protocol.V1GenerateFieldMessage] = message
	payload[protocol.V1GenerateFieldConversationMetadata] = profile.NewConversationMetadata(conversation)
	payload[protocol.V1GenerateFieldModel] = input.ResolvedModel.ID
	payload[protocol.V1GenerateFieldRequestID] = upstreamRequestID
	if language := input.Session.languageValue(); language != "" {
		payload[protocol.V1GenerateFieldLanguage] = []any{language}
	}

	innerJSON, err := json.Marshal(payload)
	if err != nil {
		return BuiltGenerateRequest{}, requestBuildError(domain.ErrorInternal, "request", "could not encode reverse payload")
	}
	outerJSON, err := profile.EncodeGenerateEnvelope(string(innerJSON))
	if err != nil {
		return BuiltGenerateRequest{}, requestBuildError(domain.ErrorUpstreamProtocolChanged, "protocol", "could not encode the reviewed envelope")
	}
	rpc := profile.GenerateRPC()
	form := url.Values{}
	form.Set(rpc.FormRequestField, string(outerJSON))
	form.Set(rpc.FormXSRFField, input.Session.xsrfTokenValue())
	query := url.Values{}
	query.Set(rpc.QueryBuildLabel, input.Session.buildLabelValue())
	query.Set(rpc.QueryRequestID, upstreamRequestID)
	query.Set(rpc.QueryResponseType, rpc.ChunkResponseType)
	query.Set(rpc.QueryXSRF, input.Session.xsrfTokenValue())
	if language := input.Session.languageValue(); language != "" {
		query.Set(rpc.QueryLanguage, language)
	}
	if sessionID := input.Session.sessionIDValue(); sessionID != "" {
		query.Set(rpc.QuerySessionID, sessionID)
	}
	return BuiltGenerateRequest{
		Request: ReverseRequest{
			Method:      http.MethodPost,
			URL:         geminiWebRPCURL(strings.TrimSpace(input.AuthUser), rpc.Path, query),
			Body:        strings.NewReader(form.Encode()),
			ContentType: "application/x-www-form-urlencoded;charset=utf-8",
			// A zero request timeout delegates to the account-bound reverse
			// transport configuration. Streaming additionally enforces its own
			// idle timeout while the response body is read incrementally.
			Timeout: 0,
		},
		UpstreamRequestID: upstreamRequestID,
		ProfileVersion:    profile.Name(),
	}, nil
}

// ValidateGenerateOptionsForProfile makes the active profile's supported
// canonical options explicit before account/model selection. It is a concrete
// Gemini Web profile check, not a generic provider capability interface.
func ValidateGenerateOptionsForProfile(options domain.GenerateOptions) error {
	if strings.TrimSpace(options.ReasoningEffort) != "" {
		return requestBuildError(domain.ErrorInvalidRequest, "options.reasoning_effort", "is not mapped by the active protocol profile")
	}
	if options.ImageOutput {
		return requestBuildError(domain.ErrorInvalidRequest, "options.image_output", "is not mapped by the active protocol profile")
	}
	if options.Temperature != nil {
		return requestBuildError(domain.ErrorInvalidRequest, "options.temperature", "is not mapped by the active protocol profile")
	}
	if options.MaxOutputTokens != nil {
		return requestBuildError(domain.ErrorInvalidRequest, "options.max_output_tokens", "is not mapped by the active protocol profile")
	}
	return nil
}

func newGenerateRequestID() (string, error) {
	bytes := make([]byte, 12)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return "req_" + hex.EncodeToString(bytes), nil
}
