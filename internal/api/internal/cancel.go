package internal

import (
	"net/http"

	"gemini-web-runtime/internal/domain"
)

type cancellationResponse struct {
	RequestID string        `json:"request_id"`
	Engine    domain.Engine `json:"engine"`
	Status    string        `json:"status"`
}

func (r *Routes) cancel(writer http.ResponseWriter, request *http.Request) {
	requestID := canonicalCancelRequestID(request.URL.Path)
	if requestID == "" || !r.runtimeService.Cancel(requestID) {
		writeRuntimeError(writer, http.StatusNotFound, newAPIError(domain.ErrorInvalidRequest, requestID))
		return
	}
	writeJSON(writer, http.StatusAccepted, cancellationResponse{
		RequestID: requestID,
		Engine:    domain.EngineGeminiWebReverse,
		Status:    "cancel_requested",
	})
}
