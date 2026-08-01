// Package internal exposes only the canonical private runtime HTTP surface.
package internal

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"gemini-web-runtime/internal/domain"
	"gemini-web-runtime/internal/runtime"
)

const (
	canonicalGeneratePath       = "/internal/v1/generate"
	canonicalGenerateStreamPath = "/internal/v1/generate/stream"
	canonicalRequestPrefix      = "/internal/v1/requests/"
	canonicalCancelSuffix       = "/cancel"
)

// Routes is the fixed internal route collection. It receives one concrete
// runtime.Service and never accepts a provider selector or compatibility
// handler. Phase 9 wraps this handler with server lifecycle/auth middleware.
type Routes struct {
	runtimeService    *runtime.Service
	heartbeatInterval time.Duration
	maxBodyBytes      int64
}

// RoutesConfig controls only canonical HTTP delivery. It cannot add routes,
// engines, providers, or upstream endpoints.
type RoutesConfig struct {
	HeartbeatInterval time.Duration
	MaxBodyBytes      int64
}

func NewRoutes(runtimeService *runtime.Service, configs ...RoutesConfig) (*Routes, error) {
	if runtimeService == nil {
		return nil, fmt.Errorf("internal API runtime service is required")
	}
	if len(configs) > 1 {
		return nil, fmt.Errorf("internal API routes accept one configuration")
	}
	config := RoutesConfig{}
	if len(configs) == 1 {
		config = configs[0]
	}
	if config.HeartbeatInterval < 0 {
		return nil, fmt.Errorf("internal API heartbeat interval must not be negative")
	}
	if config.MaxBodyBytes < 0 {
		return nil, fmt.Errorf("internal API maximum body bytes must not be negative")
	}
	if config.MaxBodyBytes == 0 {
		config.MaxBodyBytes = maxCanonicalGenerateRequestBytes
	}
	return &Routes{
		runtimeService:    runtimeService,
		heartbeatInterval: config.HeartbeatInterval,
		maxBodyBytes:      config.MaxBodyBytes,
	}, nil
}

// ServeHTTP deliberately matches the canonical path exactly. In particular,
// it does not redirect a trailing slash or expose a public compatibility
// endpoint.
func (r *Routes) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	if r == nil || r.runtimeService == nil {
		writeRuntimeError(writer, http.StatusInternalServerError, newAPIError(domain.ErrorInternal, ""))
		return
	}
	switch {
	case request.URL.Path == canonicalGeneratePath:
		if request.Method != http.MethodPost {
			writer.Header().Set("Allow", http.MethodPost)
			writeRuntimeError(writer, http.StatusMethodNotAllowed, newAPIError(domain.ErrorInvalidRequest, ""))
			return
		}
		r.generate(writer, request)
	case request.URL.Path == canonicalGenerateStreamPath:
		if request.Method != http.MethodPost {
			writer.Header().Set("Allow", http.MethodPost)
			writeRuntimeError(writer, http.StatusMethodNotAllowed, newAPIError(domain.ErrorInvalidRequest, ""))
			return
		}
		r.stream(writer, request)
	case request.URL.Path == canonicalModelsPath:
		if request.Method != http.MethodGet {
			writer.Header().Set("Allow", http.MethodGet)
			writeRuntimeError(writer, http.StatusMethodNotAllowed, newAPIError(domain.ErrorInvalidRequest, ""))
			return
		}
		r.models(writer, request)
	case request.URL.Path == canonicalAccountsPath:
		if request.Method != http.MethodGet {
			writer.Header().Set("Allow", http.MethodGet)
			writeRuntimeError(writer, http.StatusMethodNotAllowed, newAPIError(domain.ErrorInvalidRequest, ""))
			return
		}
		r.accounts(writer, request)
	case request.URL.Path == canonicalHealthLivePath:
		if request.Method != http.MethodGet {
			writer.Header().Set("Allow", http.MethodGet)
			writeRuntimeError(writer, http.StatusMethodNotAllowed, newAPIError(domain.ErrorInvalidRequest, ""))
			return
		}
		r.live(writer, request)
	case request.URL.Path == canonicalHealthReadyPath:
		if request.Method != http.MethodGet {
			writer.Header().Set("Allow", http.MethodGet)
			writeRuntimeError(writer, http.StatusMethodNotAllowed, newAPIError(domain.ErrorInvalidRequest, ""))
			return
		}
		r.ready(writer, request)
	case request.URL.Path == canonicalHealthProvidersPath:
		if request.Method != http.MethodGet {
			writer.Header().Set("Allow", http.MethodGet)
			writeRuntimeError(writer, http.StatusMethodNotAllowed, newAPIError(domain.ErrorInvalidRequest, ""))
			return
		}
		r.providers(writer, request)
	case canonicalAdminRefreshAccountID(request.URL.Path) != "":
		if request.Method != http.MethodPost {
			writer.Header().Set("Allow", http.MethodPost)
			writeRuntimeError(writer, http.StatusMethodNotAllowed, newAPIError(domain.ErrorInvalidRequest, ""))
			return
		}
		r.refreshAccount(writer, request)
	case canonicalAdminReloadAccountID(request.URL.Path) != "":
		if request.Method != http.MethodPost {
			writer.Header().Set("Allow", http.MethodPost)
			writeRuntimeError(writer, http.StatusMethodNotAllowed, newAPIError(domain.ErrorInvalidRequest, ""))
			return
		}
		r.reloadAccountCredentials(writer, request)
	case canonicalAdminTemporaryCredentialAccountID(request.URL.Path) != "":
		switch request.Method {
		case http.MethodPost:
			r.setTemporaryCredential(writer, request)
		case http.MethodDelete:
			r.clearTemporaryCredential(writer, request)
		default:
			writer.Header().Set("Allow", "POST, DELETE")
			writeRuntimeError(writer, http.StatusMethodNotAllowed, newAPIError(domain.ErrorInvalidRequest, ""))
		}
	case canonicalCancelRequestID(request.URL.Path) != "":
		if request.Method != http.MethodPost {
			writer.Header().Set("Allow", http.MethodPost)
			writeRuntimeError(writer, http.StatusMethodNotAllowed, newAPIError(domain.ErrorInvalidRequest, ""))
			return
		}
		r.cancel(writer, request)
	default:
		writeRuntimeError(writer, http.StatusNotFound, newAPIError(domain.ErrorInvalidRequest, ""))
		return
	}
}

func canonicalAdminRefreshAccountID(path string) string {
	return canonicalAdminAccountID(path, canonicalAdminRefreshSuffix)
}

func canonicalAdminReloadAccountID(path string) string {
	return canonicalAdminAccountID(path, canonicalAdminReloadSuffix)
}

func canonicalAdminAccountID(path, suffix string) string {
	if !strings.HasPrefix(path, canonicalAdminAccountPrefix) || !strings.HasSuffix(path, suffix) {
		return ""
	}
	accountID := strings.TrimSuffix(strings.TrimPrefix(path, canonicalAdminAccountPrefix), suffix)
	accountID = strings.TrimSpace(accountID)
	if accountID == "" || strings.Contains(accountID, "/") {
		return ""
	}
	return accountID
}

func canonicalCancelRequestID(path string) string {
	if !strings.HasPrefix(path, canonicalRequestPrefix) || !strings.HasSuffix(path, canonicalCancelSuffix) {
		return ""
	}
	requestID := strings.TrimSuffix(strings.TrimPrefix(path, canonicalRequestPrefix), canonicalCancelSuffix)
	if requestID == "" || strings.Contains(requestID, "/") {
		return ""
	}
	return requestID
}
