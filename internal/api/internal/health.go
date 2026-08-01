package internal

import (
	"net/http"

	"gemini-web-runtime/internal/domain"
)

type healthResponse struct {
	Engine domain.Engine `json:"engine"`
	Status string        `json:"status"`
}

type providerHealthResponse struct {
	Engine   domain.Engine           `json:"engine"`
	Status   string                  `json:"status"`
	Accounts []domain.AccountSummary `json:"accounts"`
}

func (r *Routes) live(writer http.ResponseWriter, request *http.Request) {
	writeJSON(writer, http.StatusOK, healthResponse{
		Engine: domain.EngineGeminiWebReverse,
		Status: "live",
	})
}

func (r *Routes) ready(writer http.ResponseWriter, request *http.Request) {
	status := "unavailable"
	httpStatus := http.StatusServiceUnavailable
	if r.runtimeService.Ready() {
		status = "ready"
		httpStatus = http.StatusOK
	}
	writeJSON(writer, httpStatus, healthResponse{
		Engine: domain.EngineGeminiWebReverse,
		Status: status,
	})
}

func (r *Routes) providers(writer http.ResponseWriter, request *http.Request) {
	status := "unavailable"
	if r.runtimeService.Ready() {
		status = "ready"
	}
	writeJSON(writer, http.StatusOK, providerHealthResponse{
		Engine:   domain.EngineGeminiWebReverse,
		Status:   status,
		Accounts: r.runtimeService.AccountSummaries(),
	})
}
