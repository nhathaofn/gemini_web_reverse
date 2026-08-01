package domain

import "fmt"

type ErrorCode string

const (
	ErrorInvalidRequest           ErrorCode = "invalid_request"
	ErrorAuthenticationFailed     ErrorCode = "authentication_failed"
	ErrorCredentialExpired        ErrorCode = "credential_expired"
	ErrorSessionBootstrapFailed   ErrorCode = "session_bootstrap_failed"
	ErrorSessionRefreshFailed     ErrorCode = "session_refresh_failed"
	ErrorModelNotAvailable        ErrorCode = "model_not_available"
	ErrorAccountUnavailable       ErrorCode = "account_unavailable"
	ErrorAccountOverloaded        ErrorCode = "account_overloaded"
	ErrorUpstreamRateLimited      ErrorCode = "upstream_rate_limited"
	ErrorUpstreamForbidden        ErrorCode = "upstream_forbidden"
	ErrorUpstreamProtocolChanged  ErrorCode = "upstream_protocol_changed"
	ErrorUpstreamTimeout          ErrorCode = "upstream_timeout"
	ErrorStreamDecodeFailed       ErrorCode = "stream_decode_failed"
	ErrorUploadFailed             ErrorCode = "upload_failed"
	ErrorMediaFetchFailed         ErrorCode = "media_fetch_failed"
	ErrorConversationStateInvalid ErrorCode = "conversation_state_invalid"
	ErrorToolParseFailed          ErrorCode = "tool_parse_failed"
	ErrorInternal                 ErrorCode = "internal_error"
)

// RuntimeError is the canonical error payload for both non-stream and stream
// failures. Engine is fixed rather than caller-selectable.
type RuntimeError struct {
	Code      ErrorCode `json:"code"`
	Message   string    `json:"message"`
	Retryable bool      `json:"retryable"`
	AccountID string    `json:"account_id,omitempty"`
	RequestID string    `json:"request_id,omitempty"`
	Engine    Engine    `json:"engine"`
}

func NewRuntimeError(code ErrorCode, message, requestID string) RuntimeError {
	return RuntimeError{
		Code:      code,
		Message:   message,
		RequestID: requestID,
		Engine:    EngineGeminiWebReverse,
	}
}

func (e RuntimeError) Error() string {
	if e.RequestID == "" {
		return fmt.Sprintf("%s: %s", e.Code, e.Message)
	}
	return fmt.Sprintf("%s (%s): %s", e.Code, e.RequestID, e.Message)
}

func (e RuntimeError) Validate() error {
	if !isKnownErrorCode(e.Code) {
		return invalidRequest("error.code", "unknown error code")
	}
	if e.Message == "" {
		return invalidRequest("error.message", "is required")
	}
	if e.Engine != EngineGeminiWebReverse {
		return invalidRequest("error.engine", "must be gemini_web_reverse")
	}
	return nil
}

func isKnownErrorCode(code ErrorCode) bool {
	switch code {
	case ErrorInvalidRequest,
		ErrorAuthenticationFailed,
		ErrorCredentialExpired,
		ErrorSessionBootstrapFailed,
		ErrorSessionRefreshFailed,
		ErrorModelNotAvailable,
		ErrorAccountUnavailable,
		ErrorAccountOverloaded,
		ErrorUpstreamRateLimited,
		ErrorUpstreamForbidden,
		ErrorUpstreamProtocolChanged,
		ErrorUpstreamTimeout,
		ErrorStreamDecodeFailed,
		ErrorUploadFailed,
		ErrorMediaFetchFailed,
		ErrorConversationStateInvalid,
		ErrorToolParseFailed,
		ErrorInternal:
		return true
	default:
		return false
	}
}
