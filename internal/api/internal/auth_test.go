package internal

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"gemini-web-runtime/internal/domain"
	"gemini-web-runtime/internal/security"
)

func TestAuthorizerSeparatesInferenceAndAdminTokens(t *testing.T) {
	inference, err := security.NewServiceToken([]byte("inference-token"))
	if err != nil {
		t.Fatal(err)
	}
	admin, err := security.NewServiceToken([]byte("admin-token"))
	if err != nil {
		t.Fatal(err)
	}
	authorizer, err := NewAuthorizer(AuthConfig{InferenceToken: inference, AdminToken: admin})
	if err != nil {
		t.Fatal(err)
	}
	next := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) { writer.WriteHeader(http.StatusNoContent) })

	for _, tc := range []struct {
		name  string
		path  string
		token string
		want  int
	}{
		{name: "inference permits generate", path: canonicalGeneratePath, token: "inference-token", want: http.StatusNoContent},
		{name: "admin rejected for generate", path: canonicalGeneratePath, token: "admin-token", want: http.StatusUnauthorized},
		{name: "admin permits refresh", path: canonicalAdminAccountPrefix + "primary" + canonicalAdminRefreshSuffix, token: "admin-token", want: http.StatusNoContent},
		{name: "admin permits temporary credential handoff", path: canonicalAdminAccountPrefix + "temp-client" + canonicalAdminTemporaryCredentialSuffix, token: "admin-token", want: http.StatusNoContent},
		{name: "inference rejected for refresh", path: canonicalAdminAccountPrefix + "primary" + canonicalAdminRefreshSuffix, token: "inference-token", want: http.StatusUnauthorized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, tc.path, nil)
			request.Header.Set("Authorization", "Bearer "+tc.token)
			writer := httptest.NewRecorder()
			authorizer.Wrap(next).ServeHTTP(writer, request)
			if writer.Code != tc.want {
				t.Fatalf("status = %d, want %d; body=%s", writer.Code, tc.want, writer.Body.String())
			}
		})
	}
}

func TestAuthorizerRejectsQueryTokensAndMalformedAuthorization(t *testing.T) {
	inference, _ := security.NewServiceToken([]byte("inference-token"))
	admin, _ := security.NewServiceToken([]byte("admin-token"))
	authorizer, err := NewAuthorizer(AuthConfig{InferenceToken: inference, AdminToken: admin})
	if err != nil {
		t.Fatal(err)
	}
	next := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) { writer.WriteHeader(http.StatusNoContent) })

	for _, tc := range []struct {
		name          string
		path          string
		authorization []string
	}{
		{name: "query token", path: canonicalGeneratePath + "?token=inference-token", authorization: []string{"Bearer inference-token"}},
		{name: "query encoded token", path: canonicalGeneratePath + "?%74oken=inference-token", authorization: []string{"Bearer inference-token"}},
		{name: "health query token", path: canonicalHealthLivePath + "?token=inference-token"},
		{name: "wrong scheme", path: canonicalGeneratePath, authorization: []string{"Basic inference-token"}},
		{name: "multiple headers", path: canonicalGeneratePath, authorization: []string{"Bearer inference-token", "Bearer inference-token"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, tc.path, nil)
			for _, value := range tc.authorization {
				request.Header.Add("Authorization", value)
			}
			writer := httptest.NewRecorder()
			authorizer.Wrap(next).ServeHTTP(writer, request)
			if writer.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401", writer.Code)
			}
			if got := writer.Header().Get("WWW-Authenticate"); got == "" {
				t.Fatal("missing WWW-Authenticate")
			}
			var runtimeErr domain.RuntimeError
			if err := json.Unmarshal(writer.Body.Bytes(), &runtimeErr); err != nil {
				t.Fatal(err)
			}
			if runtimeErr.Code != domain.ErrorAuthenticationFailed || runtimeErr.Engine != domain.EngineGeminiWebReverse {
				t.Fatalf("runtime error = %#v", runtimeErr)
			}
		})
	}
}

func TestAuthorizerAllowsOnlyExplicitDevelopmentLoopbackBypass(t *testing.T) {
	next := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) { writer.WriteHeader(http.StatusNoContent) })
	for _, tc := range []struct {
		name    string
		config  AuthConfig
		wantErr bool
	}{
		{name: "development IPv4 loopback", config: AuthConfig{AllowUnauthenticatedLoopback: true, Environment: "development", BoundHost: "127.0.0.1"}},
		{name: "development IPv6 loopback", config: AuthConfig{AllowUnauthenticatedLoopback: true, Environment: "development", BoundHost: "::1"}},
		{name: "production prohibited", config: AuthConfig{AllowUnauthenticatedLoopback: true, Environment: "production", BoundHost: "127.0.0.1"}, wantErr: true},
		{name: "wildcard prohibited", config: AuthConfig{AllowUnauthenticatedLoopback: true, Environment: "development", BoundHost: "0.0.0.0"}, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			authorizer, err := NewAuthorizer(tc.config)
			if tc.wantErr {
				if err == nil {
					t.Fatal("NewAuthorizer unexpectedly succeeded")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			writer := httptest.NewRecorder()
			authorizer.Wrap(next).ServeHTTP(writer, httptest.NewRequest(http.MethodPost, canonicalGeneratePath, nil))
			if writer.Code != http.StatusNoContent {
				t.Fatalf("bypass status = %d, want %d", writer.Code, http.StatusNoContent)
			}
		})
	}
}

func TestAuthorizerRejectsMissingOrSharedServiceTokensOutsideDevelopmentBypass(t *testing.T) {
	token, err := security.NewServiceToken([]byte("one-token"))
	if err != nil {
		t.Fatal(err)
	}
	for _, config := range []AuthConfig{
		{},
		{InferenceToken: token},
		{InferenceToken: token, AdminToken: token},
	} {
		if _, err := NewAuthorizer(config); err == nil {
			t.Fatalf("NewAuthorizer(%#v) unexpectedly succeeded", config)
		}
	}
}

func TestAuthorizerLeavesHealthAndUnknownRoutesUnauthenticated(t *testing.T) {
	inference, _ := security.NewServiceToken([]byte("inference-token"))
	admin, _ := security.NewServiceToken([]byte("admin-token"))
	authorizer, err := NewAuthorizer(AuthConfig{InferenceToken: inference, AdminToken: admin})
	if err != nil {
		t.Fatal(err)
	}
	next := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) { writer.WriteHeader(http.StatusNoContent) })
	for _, path := range []string{canonicalHealthLivePath, canonicalHealthReadyPath, canonicalHealthProvidersPath, "/not-a-runtime-route"} {
		writer := httptest.NewRecorder()
		authorizer.Wrap(next).ServeHTTP(writer, httptest.NewRequest(http.MethodGet, path, nil))
		if writer.Code != http.StatusNoContent {
			t.Fatalf("path %q status = %d, want %d", path, writer.Code, http.StatusNoContent)
		}
	}
}
