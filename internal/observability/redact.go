// Package observability provides safe boundary helpers. It deliberately does
// not log request or response bodies.
package observability

import (
	"net/http"
	"strings"
)

const Redacted = "[REDACTED]"

// IsSensitiveHeader identifies headers that must never be copied into logs,
// metrics, traces, canonical errors, or diagnostic output.
func IsSensitiveHeader(name string) bool {
	normalized := strings.ToLower(strings.TrimSpace(name))
	if normalized == "authorization" || normalized == "cookie" || normalized == "set-cookie" || normalized == "x-goog-authuser" || normalized == "x-goog-auth-user" || normalized == "x-api-key" || normalized == "x-service-token" || normalized == "x-inference-token" || normalized == "x-admin-token" {
		return true
	}
	return strings.Contains(normalized, "xsrf") || strings.Contains(normalized, "sapisid")
}

// IsSensitiveField covers logger/metric field names in addition to HTTP
// headers. Payload-like values are always redacted: debug configuration must
// never turn a prompt or raw reverse body into an observability value.
func IsSensitiveField(name string) bool {
	normalized := strings.ToLower(strings.TrimSpace(name))
	if IsSensitiveHeader(normalized) {
		return true
	}
	switch normalized {
	case "token", "access_token", "service_token", "inference_token", "admin_token",
		"credential", "credentials", "prompt", "request_body", "response_body",
		"body", "raw_body", "raw_upstream", "tool_arguments", "tool_result":
		return true
	default:
		return false
	}
}

// RedactHeaderValue replaces a sensitive header value while preserving a safe
// non-sensitive value for structured diagnostics.
func RedactHeaderValue(name, value string) string {
	if IsSensitiveHeader(name) {
		return Redacted
	}
	return value
}

// RedactHeaders copies headers so callers never mutate a request while
// preparing a safe log field.
func RedactHeaders(headers http.Header) http.Header {
	redacted := make(http.Header, len(headers))
	for name, values := range headers {
		canonicalName := http.CanonicalHeaderKey(name)
		if IsSensitiveHeader(name) {
			redacted[canonicalName] = []string{Redacted}
			continue
		}
		redacted[canonicalName] = append(redacted[canonicalName], values...)
	}
	return redacted
}

// RedactStringMap applies the same policy to logger field maps that use a
// string key/value representation.
func RedactStringMap(values map[string]string) map[string]string {
	redacted := make(map[string]string, len(values))
	for key, value := range values {
		if IsSensitiveField(key) {
			redacted[key] = Redacted
			continue
		}
		redacted[key] = value
	}
	return redacted
}
