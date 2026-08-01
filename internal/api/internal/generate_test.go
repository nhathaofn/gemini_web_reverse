package internal

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"testing"
	"time"

	"gemini-web-runtime/internal/accounts"
	"gemini-web-runtime/internal/domain"
	"gemini-web-runtime/internal/geminiweb"
	"gemini-web-runtime/internal/geminiweb/protocol"
	"gemini-web-runtime/internal/models"
	"gemini-web-runtime/internal/runtime"
)

func TestGenerateRouteDecodesCanonicalRequestAndReturnsFixedEngine(t *testing.T) {
	service, calls := testAPIRuntimeService(t)
	routes, err := NewRoutes(service)
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(apiGenerateRequest())
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, canonicalGeneratePath, strings.NewReader(string(body)))
	request.Header.Set("Content-Type", "application/json")
	writer := httptest.NewRecorder()
	routes.ServeHTTP(writer, request)
	if writer.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", writer.Code, writer.Body.String())
	}
	if *calls != 1 {
		t.Fatalf("reverse transport generation calls = %d, want 1", *calls)
	}
	var response domain.GenerateResponse
	if err := json.Unmarshal(writer.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Engine != domain.EngineGeminiWebReverse || response.ResolvedAccountID != "primary" || response.ResolvedModel != "gemini-fixture" || response.Conversation == nil || response.Conversation.ConversationID != "conversation-1" {
		t.Fatalf("response = %#v", response)
	}
}

func TestGenerateRouteRejectsUnknownCredentialSurfaceBeforeReverseCall(t *testing.T) {
	service, calls := testAPIRuntimeService(t)
	routes, err := NewRoutes(service)
	if err != nil {
		t.Fatal(err)
	}
	body := `{
		"request_id":"request-1",
		"account":{"mode":"auto"},
		"model":{"mode":"policy","value":"auto"},
		"input":[{"role":"user","parts":[{"type":"text","text":"hello"}]}],
		"options":{"stream":false,"image_output":false},
		"conversation":null,
		"cookie":"not-allowed"
	}`
	request := httptest.NewRequest(http.MethodPost, canonicalGeneratePath, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json; charset=utf-8")
	writer := httptest.NewRecorder()
	routes.ServeHTTP(writer, request)
	if writer.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body = %s", writer.Code, writer.Body.String())
	}
	if *calls != 0 {
		t.Fatalf("reverse transport generation calls = %d, want 0", *calls)
	}
	var runtimeErr domain.RuntimeError
	if err := json.Unmarshal(writer.Body.Bytes(), &runtimeErr); err != nil {
		t.Fatal(err)
	}
	if runtimeErr.Code != domain.ErrorInvalidRequest || runtimeErr.Engine != domain.EngineGeminiWebReverse {
		t.Fatalf("error = %#v", runtimeErr)
	}
}

func TestRoutesExposeNoCompatibilityPath(t *testing.T) {
	service, calls := testAPIRuntimeService(t)
	routes, err := NewRoutes(service)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	writer := httptest.NewRecorder()
	routes.ServeHTTP(writer, request)
	if writer.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", writer.Code)
	}
	if *calls != 0 {
		t.Fatalf("reverse transport generation calls = %d, want 0", *calls)
	}
}

func testAPIRuntimeService(t *testing.T) (*runtime.Service, *int) {
	t.Helper()
	directory := t.TempDir()
	credentialPath := filepath.Join(directory, "credential.json")
	if err := os.WriteFile(credentialPath, []byte(`{"cookie":"SID=test-session"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if goruntime.GOOS != "windows" {
		if err := os.Chmod(directory, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(credentialPath, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	store, err := geminiweb.NewCredentialStore(credentialPath, geminiweb.CredentialStoreOptions{})
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	client, err := geminiweb.NewClient(geminiweb.ClientConfig{
		AccountID: "primary",
		RoundTripper: apiRoundTripper(func(request *http.Request) (*http.Response, error) {
			switch {
			case strings.HasSuffix(request.URL.Path, protocol.BootstrapAppPathV1):
				return apiBootstrapResponse(request), nil
			case strings.HasSuffix(request.URL.Path, protocol.GenerateRPCPathV1):
				calls++
				return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(apiResponseBody(t))), Request: request}, nil
			default:
				return nil, &geminiweb.ReverseTransportError{Code: domain.ErrorUpstreamProtocolChanged}
			}
		}),
	}, store)
	if err != nil {
		t.Fatal(err)
	}
	session, err := geminiweb.NewSessionManager(client, geminiweb.SessionManagerConfig{AccountID: "primary"})
	if err != nil {
		t.Fatal(err)
	}
	if err := session.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	provider, err := geminiweb.NewGeminiWebReverseProvider(client, session)
	if err != nil {
		t.Fatal(err)
	}
	pool := accounts.NewPool(time.Now)
	account, err := pool.Add(accounts.AccountSpec{ID: "primary", MaxConcurrency: 1})
	if err != nil {
		t.Fatal(err)
	}
	account.MarkReady(time.Now())
	registry, err := models.NewRegistry(models.RegistryConfig{})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := registry.Publish("primary", []domain.ModelRecord{{
		ID:           "gemini-fixture",
		AccountID:    "primary",
		Capabilities: domain.CapabilitySet{Text: true},
		Entitled:     true,
		Healthy:      true,
		Source:       "fixture",
		DiscoveredAt: time.Now().UTC(),
	}}); err != nil {
		t.Fatal(err)
	}
	resolver, err := models.NewResolver(models.ResolverConfig{Registry: registry})
	if err != nil {
		t.Fatal(err)
	}
	service, err := runtime.NewService(runtime.ServiceConfig{
		AccountPool:      pool,
		ModelResolver:    resolver,
		ReverseProviders: map[string]*geminiweb.GeminiWebReverseProvider{"primary": provider},
	})
	if err != nil {
		t.Fatal(err)
	}
	return service, &calls
}

func apiGenerateRequest() domain.GenerateRequest {
	return domain.GenerateRequest{
		RequestID:     "request-1",
		AccountPolicy: domain.AccountPolicy{Mode: domain.AccountPolicyAuto},
		ModelSelector: domain.ModelSelector{Mode: domain.ModelSelectorPolicy, Value: "auto"},
		Input: []domain.Message{{
			Role:  domain.RoleUser,
			Parts: []domain.Part{{Type: domain.PartTypeText, Text: "hello"}},
		}},
		Options: domain.GenerateOptions{Stream: false, ImageOutput: false},
	}
}

func apiResponseBody(t *testing.T) string {
	t.Helper()
	payload := make([]any, protocol.V1ResponseCandidatesIndex+1)
	payload[protocol.V1ResponseConversationIDIndex] = "conversation-1"
	payload[protocol.V1ResponseCandidatesIndex] = []any{[]any{"choice-1", []any{"answer"}}}
	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal([]any{[]any{protocol.V1RecordNameWRBFR, "rpc", string(payloadJSON)}})
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func apiBootstrapResponse(request *http.Request) *http.Response {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(`{"SNlM0e":"fixture-xsrf","cfb2h":"fixture-build","FdrFJe":"fixture-session","qKIAYe":"fixture-push","TuX5cc":"en","models":["gemini-fixture"]}`)),
		Request:    request,
	}
}

type apiRoundTripper func(*http.Request) (*http.Response, error)

func (f apiRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}
