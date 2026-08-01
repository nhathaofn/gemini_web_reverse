package internal

import (
	"net/http"

	"gemini-web-runtime/internal/domain"
)

type modelsResponse struct {
	Engine domain.Engine          `json:"engine"`
	Models []domain.ResolvedModel `json:"models"`
}

func (r *Routes) models(writer http.ResponseWriter, request *http.Request) {
	writeJSON(writer, http.StatusOK, modelsResponse{
		Engine: domain.EngineGeminiWebReverse,
		Models: r.runtimeService.ListModels(),
	})
}
