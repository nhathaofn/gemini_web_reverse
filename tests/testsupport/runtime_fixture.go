// Package testsupport provides a near-production reverse runtime composition
// for black-box test suites. It replaces only the outbound HTTP transport with
// sanitized fixture responses; the route, auth, runtime, resolver, concrete
// GeminiWebReverseProvider, builder, and decoder are the production code.
package testsupport

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"gemini-web-runtime/internal/accounts"
	internalapi "gemini-web-runtime/internal/api"
	"gemini-web-runtime/internal/domain"
	"gemini-web-runtime/internal/geminiweb"
	"gemini-web-runtime/internal/models"
	"gemini-web-runtime/internal/runtime"
	"gemini-web-runtime/internal/security"
)

const (
	InferenceToken = "integration-inference-token"
	AdminToken     = "integration-admin-token"
)

// FixtureConfig changes only sanitized reverse transport behavior. Empty
// callbacks use valid text-generation/default-upload fixtures.
type FixtureConfig struct {
	Generate           func(*http.Request) (*http.Response, error)
	Upload             func(*http.Request) (*http.Response, error)
	Bootstrap          func(*http.Request) (*http.Response, error)
	Models             []domain.ModelRecord
	AllowCrossAccount  bool
	HeartbeatInterval  time.Duration
	MaxBodyBytes       int64
	UploadMaxFileBytes int64
}

// ReverseFixture exposes only test-safe handles needed to assert composition
// behavior. No credential value or session fields are exported.
type ReverseFixture struct {
	Service        *runtime.Service
	Routes         *internalapi.Routes
	Handler        http.Handler
	Account        *accounts.Account
	CredentialPath string
	Session        *geminiweb.SessionManager

	mu             sync.Mutex
	BootstrapCalls int
	GenerateCalls  int
	UploadCalls    int
}

// NewReverseFixture composes the production HTTP route/auth/runtime/reverse
// path around an account-local, sanitized round tripper.
func NewReverseFixture(t testing.TB, config FixtureConfig) *ReverseFixture {
	t.Helper()
	fixture := &ReverseFixture{}
	bootstrapBody := FixtureText(t, "fixtures", "bootstrap", "complete.html")
	nonStreamBody := FixtureText(t, "fixtures", "response", "non_stream_complete.txt")
	directory := t.TempDir()
	fixture.CredentialPath = filepath.Join(directory, "credential.json")
	if err := os.WriteFile(fixture.CredentialPath, []byte(`{"cookie":"SID=fixture-session"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if goruntime.GOOS != "windows" {
		if err := os.Chmod(directory, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(fixture.CredentialPath, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	store, err := geminiweb.NewCredentialStore(fixture.CredentialPath, geminiweb.CredentialStoreOptions{})
	if err != nil {
		t.Fatal(err)
	}
	client, err := geminiweb.NewClient(geminiweb.ClientConfig{
		AccountID: "primary",
		RoundTripper: RoundTripperFunc(func(request *http.Request) (*http.Response, error) {
			switch {
			case request.Method == http.MethodGet:
				fixture.incrementBootstrap()
				if config.Bootstrap != nil {
					return config.Bootstrap(request)
				}
				return Response(request, http.StatusOK, bootstrapBody), nil
			case request.Method == http.MethodPost && strings.HasPrefix(request.Header.Get("Content-Type"), "multipart/form-data"):
				fixture.incrementUpload()
				if config.Upload != nil {
					return config.Upload(request)
				}
				return Response(request, http.StatusOK, "fixture-file-reference"), nil
			case request.Method == http.MethodPost:
				fixture.incrementGenerate()
				if config.Generate != nil {
					return config.Generate(request)
				}
				return Response(request, http.StatusOK, nonStreamBody), nil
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
	fixture.Session = session
	uploadMaxFileBytes := config.UploadMaxFileBytes
	if uploadMaxFileBytes == 0 {
		uploadMaxFileBytes = 1 << 20
	}
	provider, err := geminiweb.NewGeminiWebReverseProvider(client, session, geminiweb.GeminiWebReverseProviderConfig{
		StreamIdleTimeout: time.Second,
		UploadLimits: geminiweb.UploadLimits{
			MaxFiles:      3,
			MaxFileBytes:  uploadMaxFileBytes,
			MaxTotalBytes: uploadMaxFileBytes * 2,
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	pool := accounts.NewPool(time.Now)
	account, err := pool.Add(accounts.AccountSpec{ID: "primary", MaxConcurrency: 1})
	if err != nil {
		t.Fatal(err)
	}
	account.MarkReady(time.Now())
	fixture.Account = account
	registry, err := models.NewRegistry(models.RegistryConfig{})
	if err != nil {
		t.Fatal(err)
	}
	modelRecords := config.Models
	if len(modelRecords) == 0 {
		modelRecords = []domain.ModelRecord{FixtureModel("primary", "gemini-fixture-thinking")}
	}
	if _, _, err := registry.Publish("primary", modelRecords); err != nil {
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
		ToolEmulation: geminiweb.ToolEmulationConfig{
			Enabled:             true,
			RequireRequestOptIn: true,
			StrictEnvelope:      true,
			MaxEnvelopeBytes:    128 * 1024,
			MaxArgumentsDepth:   16,
		},
		AllowCrossAccountRetryBeforeStream: config.AllowCrossAccount,
	})
	if err != nil {
		t.Fatal(err)
	}
	fixture.Service = service
	routes, err := internalapi.NewRoutes(service, internalapi.RoutesConfig{
		HeartbeatInterval: config.HeartbeatInterval,
		MaxBodyBytes:      config.MaxBodyBytes,
	})
	if err != nil {
		t.Fatal(err)
	}
	fixture.Routes = routes
	inference, err := security.NewServiceToken([]byte(InferenceToken))
	if err != nil {
		t.Fatal(err)
	}
	admin, err := security.NewServiceToken([]byte(AdminToken))
	if err != nil {
		t.Fatal(err)
	}
	authorizer, err := internalapi.NewAuthorizer(internalapi.AuthConfig{InferenceToken: inference, AdminToken: admin})
	if err != nil {
		t.Fatal(err)
	}
	fixture.Handler = authorizer.Wrap(routes)
	return fixture
}

// FixtureModel returns a usable, dynamically discovered record suitable for a
// sanitized fixture. It is not a production model catalog.
func FixtureModel(accountID, id string) domain.ModelRecord {
	return domain.ModelRecord{
		ID:        id,
		AccountID: accountID,
		Capabilities: domain.CapabilitySet{
			Text:        true,
			ImageInput:  true,
			ImageOutput: true,
			Reasoning:   true,
			Research:    true,
		},
		Entitled:     true,
		Healthy:      true,
		Source:       "fixture",
		DiscoveredAt: time.Now().UTC(),
	}
}

// RuntimeRequest is a complete canonical request suitable for HTTP encoding.
func RuntimeRequest(requestID string) domain.GenerateRequest {
	return domain.GenerateRequest{
		RequestID:     requestID,
		AccountPolicy: domain.AccountPolicy{Mode: domain.AccountPolicyAuto},
		ModelSelector: domain.ModelSelector{Mode: domain.ModelSelectorExact, Value: "gemini-fixture-thinking"},
		Input: []domain.Message{{
			Role:  domain.RoleUser,
			Parts: []domain.Part{{Type: domain.PartTypeText, Text: "fixture request"}},
		}},
		Options: domain.GenerateOptions{Stream: false, ImageOutput: false},
	}
}

// EncodeRequest serializes a canonical request for the production HTTP route.
func EncodeRequest(t testing.TB, request domain.GenerateRequest) []byte {
	t.Helper()
	data, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// NewJSONRequest creates an authenticated canonical route request.
func NewJSONRequest(t testing.TB, method, path, token string, body []byte) *http.Request {
	t.Helper()
	request, err := http.NewRequest(method, path, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	return request
}

// Response provides a minimal reverse HTTP response for a fixture transport.
func Response(request *http.Request, status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    request,
	}
}

// FixtureText reads an existing sanitized fixture without re-encoding private
// protocol records outside internal/geminiweb.
func FixtureText(t testing.TB, elements ...string) string {
	t.Helper()
	root := projectRoot(t)
	path := filepath.Join(append([]string{root}, elements...)...)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// ChunkedReadCloser preserves stream chunks so tests can verify that the
// production stream decoder consumes incremental upstream bytes.
type ChunkedReadCloser struct {
	mu     sync.Mutex
	chunks [][]byte
	reads  int
}

func NewChunkedReadCloser(chunks ...string) *ChunkedReadCloser {
	values := make([][]byte, 0, len(chunks))
	for _, chunk := range chunks {
		values = append(values, []byte(chunk))
	}
	return &ChunkedReadCloser{chunks: values}
}

func (r *ChunkedReadCloser) Read(destination []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.reads++
	if len(r.chunks) == 0 {
		return 0, io.EOF
	}
	chunk := r.chunks[0]
	count := copy(destination, chunk)
	if count == len(chunk) {
		r.chunks = r.chunks[1:]
	} else {
		r.chunks[0] = chunk[count:]
	}
	return count, nil
}

func (*ChunkedReadCloser) Close() error { return nil }

func (r *ChunkedReadCloser) Reads() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.reads
}

// RoundTripperFunc adapts a fixture callback to the standard HTTP transport.
type RoundTripperFunc func(*http.Request) (*http.Response, error)

func (f RoundTripperFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func (f *ReverseFixture) incrementBootstrap() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.BootstrapCalls++
}

func (f *ReverseFixture) incrementGenerate() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.GenerateCalls++
}

func (f *ReverseFixture) incrementUpload() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.UploadCalls++
}

func projectRoot(t testing.TB) string {
	t.Helper()
	current, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(current, "go.mod")); err == nil {
			return current
		}
		parent := filepath.Dir(current)
		if parent == current {
			t.Fatal("could not locate project root")
		}
		current = parent
	}
}
