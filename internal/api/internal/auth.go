package internal

import (
	"fmt"
	"net"
	"net/http"
	"strings"

	"gemini-web-runtime/internal/domain"
	"gemini-web-runtime/internal/security"
)

const (
	canonicalModelsPath                     = "/internal/v1/models"
	canonicalAccountsPath                   = "/internal/v1/accounts"
	canonicalHealthLivePath                 = "/internal/v1/health/live"
	canonicalHealthReadyPath                = "/internal/v1/health/ready"
	canonicalHealthProvidersPath            = "/internal/v1/health/providers"
	canonicalAdminAccountPrefix             = "/internal/v1/admin/accounts/"
	canonicalAdminRefreshSuffix             = "/refresh"
	canonicalAdminReloadSuffix              = "/reload-credentials"
	canonicalAdminTemporaryCredentialSuffix = "/temporary-credential"
	internalServiceBearerRealm              = "gemini-web-runtime"
)

type authScope uint8

const (
	authScopeNone authScope = iota
	authScopeInference
	authScopeAdmin
)

// AuthConfig supplies already-loaded, digest-only backend service tokens to
// the canonical API boundary. These tokens are unrelated to Gemini Web
// credentials and cannot select an inference provider.
type AuthConfig struct {
	InferenceToken               *security.ServiceToken
	AdminToken                   *security.ServiceToken
	AllowUnauthenticatedLoopback bool
	Environment                  string
	BoundHost                    string
}

// Authorizer applies the fixed inference/admin split around canonical routes.
// It does not read token files, expose a public login flow, or authenticate to
// Gemini Web.
type Authorizer struct {
	inferenceToken *security.ServiceToken
	adminToken     *security.ServiceToken
	allowBypass    bool
}

func NewAuthorizer(config AuthConfig) (*Authorizer, error) {
	allowBypass := config.AllowUnauthenticatedLoopback
	if allowBypass {
		if strings.TrimSpace(config.Environment) != "development" || !isLoopbackBindHost(config.BoundHost) {
			return nil, fmt.Errorf("unauthenticated internal API requires explicit development loopback binding")
		}
		return &Authorizer{allowBypass: true}, nil
	}
	if config.InferenceToken == nil {
		return nil, fmt.Errorf("internal API inference service token is required")
	}
	if config.AdminToken == nil {
		return nil, fmt.Errorf("internal API admin service token is required")
	}
	if config.InferenceToken.Same(config.AdminToken) {
		return nil, fmt.Errorf("internal API inference and admin service tokens must differ")
	}
	return &Authorizer{
		inferenceToken: config.InferenceToken,
		adminToken:     config.AdminToken,
	}, nil
}

// Wrap returns a handler for exactly the fixed canonical route inventory.
// Health endpoints remain intentionally unauthenticated, as defined by the
// canonical OpenAPI contract; all other recognized internal routes require
// their matching bearer token unless the explicit development bypass applies.
func (a *Authorizer) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if next == nil || a == nil {
			writeRuntimeError(writer, http.StatusInternalServerError, newAPIError(domain.ErrorInternal, HTTPRequestID(request.Context())))
			return
		}
		scope := canonicalRouteAuthScope(request.URL.Path)
		if scope == authScopeNone {
			next.ServeHTTP(writer, request)
			return
		}
		if requestHasCredentialQuery(request) {
			writeAuthenticationFailure(writer, request)
			return
		}
		if scope == authScopeInference && isCanonicalHealthPath(request.URL.Path) {
			next.ServeHTTP(writer, request)
			return
		}
		if a.allowBypass {
			next.ServeHTTP(writer, request)
			return
		}

		expected := a.inferenceToken
		if scope == authScopeAdmin {
			expected = a.adminToken
		}
		presented, ok := bearerToken(request)
		if !ok || !expected.Matches(presented) {
			writeAuthenticationFailure(writer, request)
			return
		}
		next.ServeHTTP(writer, request)
	})
}

func canonicalRouteAuthScope(path string) authScope {
	switch {
	case path == canonicalGeneratePath,
		path == canonicalGenerateStreamPath,
		path == canonicalModelsPath,
		path == canonicalAccountsPath,
		canonicalCancelRequestID(path) != "":
		return authScopeInference
	case path == canonicalHealthLivePath,
		path == canonicalHealthReadyPath,
		path == canonicalHealthProvidersPath:
		return authScopeInference
	case canonicalAdminRefreshAccountID(path) != "", canonicalAdminReloadAccountID(path) != "", canonicalAdminTemporaryCredentialAccountID(path) != "":
		return authScopeAdmin
	default:
		return authScopeNone
	}
}

func canonicalAdminTemporaryCredentialAccountID(path string) string {
	return canonicalAdminAccountID(path, canonicalAdminTemporaryCredentialSuffix)
}

func isCanonicalHealthPath(path string) bool {
	return path == canonicalHealthLivePath || path == canonicalHealthReadyPath || path == canonicalHealthProvidersPath
}

func bearerToken(request *http.Request) (string, bool) {
	if request == nil || len(request.Header.Values("Authorization")) != 1 {
		return "", false
	}
	parts := strings.Fields(request.Header.Get("Authorization"))
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || parts[1] == "" {
		return "", false
	}
	return parts[1], true
}

func requestHasCredentialQuery(request *http.Request) bool {
	if request == nil || request.URL == nil {
		return false
	}
	for key := range request.URL.Query() {
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "token", "access_token", "service_token", "inference_token", "admin_token", "authorization", "bearer", "api_key":
			return true
		}
	}
	return false
}

func isLoopbackBindHost(host string) bool {
	host = strings.TrimSpace(host)
	if parsed := net.ParseIP(host); parsed != nil {
		return parsed.IsLoopback()
	}
	return false
}

func writeAuthenticationFailure(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("WWW-Authenticate", `Bearer realm="`+internalServiceBearerRealm+`"`)
	runtimeErr := domain.NewRuntimeError(domain.ErrorAuthenticationFailed, "internal service authentication failed", HTTPRequestID(request.Context()))
	writeRuntimeError(writer, http.StatusUnauthorized, &runtimeErr)
}
