package internal

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"gemini-web-runtime/internal/domain"
)

// The canonical request can contain the configured 50 MiB total of inline
// base64 data. This ceiling includes base64 expansion and JSON framing; the
// concrete provider still applies stricter decoded file/aggregate limits and
// never treats a truncated request as success. Phase 9 binds the server-level
// body policy before exposing this internal handler on a listener.
const maxCanonicalGenerateRequestBytes = 70 << 20

func (r *Routes) generate(writer http.ResponseWriter, request *http.Request) {
	if !isJSONContentType(request.Header.Get("Content-Type")) {
		writeRuntimeError(writer, http.StatusUnsupportedMediaType, newAPIError(domain.ErrorInvalidRequest, ""))
		return
	}
	body, err := io.ReadAll(io.LimitReader(request.Body, r.maxBodyBytes+1))
	if err != nil || int64(len(body)) > r.maxBodyBytes {
		writeRuntimeError(writer, http.StatusBadRequest, newAPIError(domain.ErrorInvalidRequest, ""))
		return
	}
	canonicalRequest, err := domain.DecodeGenerateRequest(body)
	if err != nil {
		writeRuntimeError(writer, http.StatusBadRequest, newAPIError(domain.ErrorInvalidRequest, ""))
		return
	}
	response, err := r.runtimeService.Generate(request.Context(), canonicalRequest)
	if err != nil {
		writeRuntimeError(writer, httpStatusForGenerationError(err), runtimeErrorFrom(err, canonicalRequest.RequestID))
		return
	}
	writeJSON(writer, http.StatusOK, response)
}

func isJSONContentType(value string) bool {
	mediaType := strings.ToLower(strings.TrimSpace(strings.Split(value, ";")[0]))
	return mediaType == "application/json"
}

func newAPIError(code domain.ErrorCode, requestID string) *domain.RuntimeError {
	message := "canonical runtime request failed"
	if code == domain.ErrorInvalidRequest {
		message = "canonical runtime request is invalid"
	}
	err := domain.NewRuntimeError(code, message, requestID)
	return &err
}

func runtimeErrorFrom(err error, requestID string) *domain.RuntimeError {
	var runtimeErr *domain.RuntimeError
	if errors.As(err, &runtimeErr) {
		copy := *runtimeErr
		if copy.RequestID == "" {
			copy.RequestID = requestID
		}
		copy.Engine = domain.EngineGeminiWebReverse
		return &copy
	}
	return newAPIError(domain.ErrorInternal, requestID)
}

func httpStatusForGenerationError(err error) int {
	var runtimeErr *domain.RuntimeError
	if !errors.As(err, &runtimeErr) {
		return http.StatusInternalServerError
	}
	switch runtimeErr.Code {
	case domain.ErrorInvalidRequest, domain.ErrorConversationStateInvalid, domain.ErrorToolParseFailed:
		return http.StatusBadRequest
	case domain.ErrorAuthenticationFailed:
		return http.StatusUnauthorized
	case domain.ErrorModelNotAvailable:
		return http.StatusNotFound
	case domain.ErrorAccountUnavailable, domain.ErrorAccountOverloaded, domain.ErrorUpstreamRateLimited:
		return http.StatusServiceUnavailable
	case domain.ErrorUpstreamForbidden, domain.ErrorUpstreamProtocolChanged, domain.ErrorUpstreamTimeout, domain.ErrorSessionBootstrapFailed, domain.ErrorSessionRefreshFailed, domain.ErrorCredentialExpired:
		return http.StatusBadGateway
	default:
		return http.StatusInternalServerError
	}
}

func writeRuntimeError(writer http.ResponseWriter, status int, runtimeErr *domain.RuntimeError) {
	if runtimeErr == nil {
		runtimeErr = newAPIError(domain.ErrorInternal, "")
	}
	writeJSON(writer, status, runtimeErr)
}

func writeJSON(writer http.ResponseWriter, status int, value any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(value)
}
