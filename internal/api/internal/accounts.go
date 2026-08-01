package internal

import (
	"io"
	"net/http"

	"gemini-web-runtime/internal/domain"
)

const maxTemporaryCredentialBytes = 64 << 10

type accountsResponse struct {
	Engine   domain.Engine           `json:"engine"`
	Accounts []domain.AccountSummary `json:"accounts"`
}

type adminActionResponse struct {
	AccountID string        `json:"account_id"`
	Engine    domain.Engine `json:"engine"`
	Status    string        `json:"status"`
}

func (r *Routes) accounts(writer http.ResponseWriter, request *http.Request) {
	writeJSON(writer, http.StatusOK, accountsResponse{
		Engine:   domain.EngineGeminiWebReverse,
		Accounts: r.runtimeService.AccountSummaries(),
	})
}

func (r *Routes) refreshAccount(writer http.ResponseWriter, request *http.Request) {
	accountID := canonicalAdminRefreshAccountID(request.URL.Path)
	if accountID == "" || !emptyRequestBody(request) {
		writeRuntimeError(writer, http.StatusBadRequest, newAPIError(domain.ErrorInvalidRequest, HTTPRequestID(request.Context())))
		return
	}
	if err := r.runtimeService.RefreshAccount(request.Context(), accountID); err != nil {
		writeRuntimeError(writer, httpStatusForGenerationError(err), runtimeErrorFrom(err, HTTPRequestID(request.Context())))
		return
	}
	writeJSON(writer, http.StatusAccepted, adminActionResponse{
		AccountID: accountID,
		Engine:    domain.EngineGeminiWebReverse,
		Status:    "refresh_completed",
	})
}

func (r *Routes) reloadAccountCredentials(writer http.ResponseWriter, request *http.Request) {
	accountID := canonicalAdminReloadAccountID(request.URL.Path)
	if accountID == "" || !emptyRequestBody(request) {
		writeRuntimeError(writer, http.StatusBadRequest, newAPIError(domain.ErrorInvalidRequest, HTTPRequestID(request.Context())))
		return
	}
	if err := r.runtimeService.ReloadAccountCredentials(request.Context(), accountID); err != nil {
		writeRuntimeError(writer, httpStatusForGenerationError(err), runtimeErrorFrom(err, HTTPRequestID(request.Context())))
		return
	}
	writeJSON(writer, http.StatusAccepted, adminActionResponse{
		AccountID: accountID,
		Engine:    domain.EngineGeminiWebReverse,
		Status:    "credentials_reloaded",
	})
}

func (r *Routes) setTemporaryCredential(writer http.ResponseWriter, request *http.Request) {
	accountID := canonicalAdminTemporaryCredentialAccountID(request.URL.Path)
	if accountID == "" || request.Body == nil || !isJSONContentType(request.Header.Get("Content-Type")) {
		writeRuntimeError(writer, http.StatusBadRequest, newAPIError(domain.ErrorInvalidRequest, HTTPRequestID(request.Context())))
		return
	}
	body, err := io.ReadAll(io.LimitReader(request.Body, maxTemporaryCredentialBytes+1))
	if err != nil || len(body) == 0 || len(body) > maxTemporaryCredentialBytes {
		zeroBytes(body)
		writeRuntimeError(writer, http.StatusBadRequest, newAPIError(domain.ErrorInvalidRequest, HTTPRequestID(request.Context())))
		return
	}
	defer zeroBytes(body)
	if err := r.runtimeService.SetTemporaryCredential(request.Context(), accountID, body); err != nil {
		writeRuntimeError(writer, httpStatusForGenerationError(err), runtimeErrorFrom(err, HTTPRequestID(request.Context())))
		return
	}
	writeJSON(writer, http.StatusAccepted, adminActionResponse{
		AccountID: accountID,
		Engine:    domain.EngineGeminiWebReverse,
		Status:    "temporary_credentials_active",
	})
}

func (r *Routes) clearTemporaryCredential(writer http.ResponseWriter, request *http.Request) {
	accountID := canonicalAdminTemporaryCredentialAccountID(request.URL.Path)
	if accountID == "" || !emptyRequestBody(request) {
		writeRuntimeError(writer, http.StatusBadRequest, newAPIError(domain.ErrorInvalidRequest, HTTPRequestID(request.Context())))
		return
	}
	if err := r.runtimeService.ClearTemporaryCredential(request.Context(), accountID); err != nil {
		writeRuntimeError(writer, httpStatusForGenerationError(err), runtimeErrorFrom(err, HTTPRequestID(request.Context())))
		return
	}
	writeJSON(writer, http.StatusAccepted, adminActionResponse{
		AccountID: accountID,
		Engine:    domain.EngineGeminiWebReverse,
		Status:    "temporary_credentials_cleared",
	})
}

func zeroBytes(value []byte) {
	for index := range value {
		value[index] = 0
	}
}

// emptyRequestBody keeps fixed admin actions free of unmodeled payloads. It
// reads at most one byte, so an unexpected chunked body cannot allocate or be
// accidentally treated as an alternate command surface.
func emptyRequestBody(request *http.Request) bool {
	if request == nil || request.Body == nil {
		return true
	}
	if request.ContentLength > 0 {
		return false
	}
	data, err := io.ReadAll(io.LimitReader(request.Body, 1))
	return err == nil && len(data) == 0
}
