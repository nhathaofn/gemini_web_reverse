package integration

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"gemini-web-runtime/internal/domain"
	"gemini-web-runtime/tests/testsupport"
)

func TestGenerateRouteUsesFixedReverseCompositionForExactModel(t *testing.T) {
	fixture := testsupport.NewReverseFixture(t, testsupport.FixtureConfig{})
	request := testsupport.RuntimeRequest("integration-generate")
	recorder := httptest.NewRecorder()
	fixture.Handler.ServeHTTP(recorder, testsupport.NewJSONRequest(t, http.MethodPost, "/internal/v1/generate", testsupport.InferenceToken, testsupport.EncodeRequest(t, request)))

	if recorder.Code != http.StatusOK {
		t.Fatalf("generate status = %d, body=%s", recorder.Code, recorder.Body.String())
	}
	if fixture.GenerateCalls != 1 || fixture.UploadCalls != 0 {
		t.Fatalf("reverse calls = generate:%d upload:%d", fixture.GenerateCalls, fixture.UploadCalls)
	}
	var response domain.GenerateResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Engine != domain.EngineGeminiWebReverse || response.ResolvedAccountID != "primary" || response.RequestedModel != "gemini-fixture-thinking" || response.ResolvedModel != "gemini-fixture-thinking" {
		t.Fatalf("canonical response identity = %#v", response)
	}
	if len(response.Output) != 1 || response.Output[0].Type != domain.PartTypeText || response.Output[0].Text != "answer" {
		t.Fatalf("reverse decoder output = %#v", response.Output)
	}
	if response.Conversation == nil || response.Conversation.ConversationID != "conversation-1" || response.Conversation.AccountID != "primary" {
		t.Fatalf("canonical conversation = %#v", response.Conversation)
	}
}

func TestStreamingRouteConsumesIncrementalReverseBytesAndFlushesCanonicalEvents(t *testing.T) {
	var body *testsupport.ChunkedReadCloser
	fixture := testsupport.NewReverseFixture(t, testsupport.FixtureConfig{
		Generate: func(request *http.Request) (*http.Response, error) {
			stream := testsupport.FixtureText(t, "fixtures", "stream", "split_records.txt")
			body = testsupport.NewChunkedReadCloser(stream[:5], stream[5:61], stream[61:])
			return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: body, Request: request}, nil
		},
	})
	request := testsupport.RuntimeRequest("integration-stream")
	request.Options.Stream = true
	recorder := httptest.NewRecorder()
	fixture.Handler.ServeHTTP(recorder, testsupport.NewJSONRequest(t, http.MethodPost, "/internal/v1/generate/stream", testsupport.InferenceToken, testsupport.EncodeRequest(t, request)))

	if recorder.Code != http.StatusOK {
		t.Fatalf("stream status = %d, body=%s", recorder.Code, recorder.Body.String())
	}
	if body == nil || body.Reads() < 3 || fixture.GenerateCalls != 1 {
		t.Fatalf("stream did not consume the fixture incrementally: body=%#v calls=%d", body, fixture.GenerateCalls)
	}
	output := recorder.Body.String()
	for _, eventType := range []string{"response.started", "model.resolved", "text.delta", "conversation.updated", "response.completed"} {
		if !strings.Contains(output, "event: "+eventType) {
			t.Fatalf("SSE output is missing %q: %s", eventType, output)
		}
	}
	if !strings.Contains(output, `"delta":"Hel"`) || !strings.Contains(output, `"delta":"lo"`) || !strings.Contains(output, `"delta":" world"`) {
		t.Fatalf("SSE output did not retain upstream cumulative deltas: %s", output)
	}
	if !recorder.Flushed {
		t.Fatal("streaming route did not flush the response")
	}
}

func TestStreamingRouteCancellationPropagatesToTheActiveReverseBody(t *testing.T) {
	body := newBlockingBody()
	fixture := testsupport.NewReverseFixture(t, testsupport.FixtureConfig{
		Generate: func(request *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: body, Request: request}, nil
		},
	})
	request := testsupport.RuntimeRequest("integration-cancel")
	request.Options.Stream = true
	writer := &synchronizedResponseWriter{header: make(http.Header)}
	done := make(chan struct{})
	go func() {
		fixture.Handler.ServeHTTP(writer, testsupport.NewJSONRequest(t, http.MethodPost, "/internal/v1/generate/stream", testsupport.InferenceToken, testsupport.EncodeRequest(t, request)))
		close(done)
	}()

	select {
	case <-body.started:
	case <-time.After(2 * time.Second):
		t.Fatal("upstream stream body was not read")
	}
	cancelRecorder := httptest.NewRecorder()
	fixture.Handler.ServeHTTP(cancelRecorder, testsupport.NewJSONRequest(t, http.MethodPost, "/internal/v1/requests/integration-cancel/cancel", testsupport.InferenceToken, nil))
	if cancelRecorder.Code != http.StatusAccepted {
		t.Fatalf("cancel status = %d, body=%s", cancelRecorder.Code, cancelRecorder.Body.String())
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("stream handler did not stop after cancellation")
	}
	select {
	case <-body.closed:
	case <-time.After(2 * time.Second):
		t.Fatal("reverse response body was not closed after cancellation")
	}
}

func TestUploadToolHistoryHealthAndCredentialMaintenanceUseTheSameComposition(t *testing.T) {
	var mu sync.Mutex
	order := make([]string, 0, 2)
	toolHistoryObserved := false
	fixture := testsupport.NewReverseFixture(t, testsupport.FixtureConfig{
		Upload: func(request *http.Request) (*http.Response, error) {
			mu.Lock()
			order = append(order, "upload")
			mu.Unlock()
			if !strings.HasPrefix(request.Header.Get("Content-Type"), "multipart/form-data") {
				t.Fatalf("upload content type = %q", request.Header.Get("Content-Type"))
			}
			return testsupport.Response(request, http.StatusOK, "fixture-file-reference"), nil
		},
		Generate: func(request *http.Request) (*http.Response, error) {
			mu.Lock()
			order = append(order, "generate")
			mu.Unlock()
			body, err := io.ReadAll(request.Body)
			if err != nil {
				t.Fatal(err)
			}
			form, err := url.ParseQuery(string(body))
			if err != nil {
				t.Fatal(err)
			}
			var toolNonce string
			for _, values := range form {
				for _, value := range values {
					if strings.Contains(value, "GWR_TOOL_HISTORY_RESULT") {
						toolHistoryObserved = true
						toolNonce = nonceFromToolPrompt(value)
					}
				}
			}
			responseBody := testsupport.FixtureText(t, "fixtures", "response", "non_stream_complete.txt")
			if toolNonce != "" {
				envelope := `<GWR_TOOL_CALLS nonce="` + toolNonce + `">{"calls":[{"name":"lookup","arguments":{"query":"fixture"}}]}</GWR_TOOL_CALLS>`
				// The fixture is a JSON record whose payload is itself JSON. Escape
				// the envelope for both layers while retaining the sanitized fixture
				// shape rather than constructing a private-protocol payload here.
				responseBody = strings.Replace(responseBody, "answer", strings.ReplaceAll(envelope, `"`, `\\\"`), 1)
			}
			return testsupport.Response(request, http.StatusOK, responseBody), nil
		},
	})

	uploadRequest := testsupport.RuntimeRequest("integration-upload")
	uploadRequest.Input[0].Parts = append(uploadRequest.Input[0].Parts, domain.Part{
		Type: domain.PartTypeInlineData,
		InlineData: &domain.InlineData{
			MIMEType: "text/plain",
			Data:     "aGVsbG8=",
		},
	})
	uploadRecorder := httptest.NewRecorder()
	fixture.Handler.ServeHTTP(uploadRecorder, testsupport.NewJSONRequest(t, http.MethodPost, "/internal/v1/generate", testsupport.InferenceToken, testsupport.EncodeRequest(t, uploadRequest)))
	if uploadRecorder.Code != http.StatusOK || fixture.UploadCalls != 1 {
		t.Fatalf("upload generate status=%d uploads=%d body=%s", uploadRecorder.Code, fixture.UploadCalls, uploadRecorder.Body.String())
	}
	mu.Lock()
	if len(order) < 2 || order[0] != "upload" || order[1] != "generate" {
		mu.Unlock()
		t.Fatalf("reverse call order = %v, want upload then generate", order)
	}
	mu.Unlock()

	toolRequest := testsupport.RuntimeRequest("integration-tool-history")
	toolRequest.Options.AllowEmulatedTool = true
	toolRequest.Tools = []domain.ToolDefinition{{
		Name:        "lookup",
		Description: "Fixture lookup",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"query":{"type":"string"}},"required":["query"],"additionalProperties":false}`),
	}}
	toolRequest.Input = []domain.Message{
		{Role: domain.RoleAssistant, Parts: []domain.Part{{Type: domain.PartTypeToolCall, ToolCall: &domain.ToolCall{ID: "call-1", Name: "lookup", Arguments: json.RawMessage(`{"query":"fixture"}`)}}}},
		{Role: domain.RoleTool, Parts: []domain.Part{{Type: domain.PartTypeToolResult, ToolResult: &domain.ToolResult{ToolCallID: "call-1", Content: json.RawMessage(`{"result":"fixture"}`)}}}},
		{Role: domain.RoleUser, Parts: []domain.Part{{Type: domain.PartTypeText, Text: "continue"}}},
	}
	toolRecorder := httptest.NewRecorder()
	fixture.Handler.ServeHTTP(toolRecorder, testsupport.NewJSONRequest(t, http.MethodPost, "/internal/v1/generate", testsupport.InferenceToken, testsupport.EncodeRequest(t, toolRequest)))
	if toolRecorder.Code != http.StatusOK || !toolHistoryObserved {
		t.Fatalf("tool history status=%d observed=%t body=%s", toolRecorder.Code, toolHistoryObserved, toolRecorder.Body.String())
	}
	var toolResponse domain.GenerateResponse
	if err := json.Unmarshal(toolRecorder.Body.Bytes(), &toolResponse); err != nil {
		t.Fatal(err)
	}
	if len(toolResponse.Output) != 1 || toolResponse.Output[0].Type != domain.PartTypeToolCall || toolResponse.Output[0].ToolCall == nil || toolResponse.Output[0].ToolCall.Name != "lookup" {
		t.Fatalf("emulated tool output = %#v", toolResponse.Output)
	}

	readyRequest, err := http.NewRequest(http.MethodGet, "/internal/v1/health/ready", nil)
	if err != nil {
		t.Fatal(err)
	}
	readyRecorder := httptest.NewRecorder()
	fixture.Handler.ServeHTTP(readyRecorder, readyRequest)
	if readyRecorder.Code != http.StatusOK {
		t.Fatalf("initial readiness status=%d", readyRecorder.Code)
	}
	fixture.Account.MarkUnhealthy(domain.ErrorSessionRefreshFailed, time.Now())
	unreadyRecorder := httptest.NewRecorder()
	fixture.Handler.ServeHTTP(unreadyRecorder, readyRequest)
	if unreadyRecorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("unready status=%d", unreadyRecorder.Code)
	}
	fixture.Account.MarkReady(time.Now())

	bootstrapBeforeReload := fixture.BootstrapCalls
	if err := os.WriteFile(fixture.CredentialPath, []byte(`{"cookie":"SID=rotated-fixture-session"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(fixture.CredentialPath, time.Now(), time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	reloadRecorder := httptest.NewRecorder()
	fixture.Handler.ServeHTTP(reloadRecorder, testsupport.NewJSONRequest(t, http.MethodPost, "/internal/v1/admin/accounts/primary/reload-credentials", testsupport.AdminToken, nil))
	if reloadRecorder.Code != http.StatusAccepted || fixture.BootstrapCalls <= bootstrapBeforeReload {
		t.Fatalf("credential reload status=%d bootstrap=%d before=%d body=%s", reloadRecorder.Code, fixture.BootstrapCalls, bootstrapBeforeReload, reloadRecorder.Body.String())
	}
}

type blockingBody struct {
	started   chan struct{}
	closed    chan struct{}
	startOnce sync.Once
	closeOnce sync.Once
}

func newBlockingBody() *blockingBody {
	return &blockingBody{started: make(chan struct{}), closed: make(chan struct{})}
}

func (b *blockingBody) Read([]byte) (int, error) {
	b.startOnce.Do(func() { close(b.started) })
	<-b.closed
	return 0, io.EOF
}

func (b *blockingBody) Close() error {
	b.closeOnce.Do(func() { close(b.closed) })
	return nil
}

type synchronizedResponseWriter struct {
	mu     sync.Mutex
	header http.Header
	status int
	body   bytes.Buffer
}

func (w *synchronizedResponseWriter) Header() http.Header { return w.header }

func (w *synchronizedResponseWriter) WriteHeader(status int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.status == 0 {
		w.status = status
	}
}

func (w *synchronizedResponseWriter) Write(value []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.body.Write(value)
}

func (*synchronizedResponseWriter) Flush() {}

func nonceFromToolPrompt(value string) string {
	var decoded any
	if json.Unmarshal([]byte(value), &decoded) == nil {
		return nonceFromStructuredToolPrompt(decoded, 0)
	}
	return nonceFromToolText(value)
}

// nonceFromStructuredToolPrompt deliberately traverses JSON values rather
// than reverse request indices. The test needs only the application-level
// emulation nonce; the private request shape remains owned by geminiweb.
func nonceFromStructuredToolPrompt(value any, depth int) string {
	if depth > 8 {
		return ""
	}
	switch typed := value.(type) {
	case string:
		if nonce := nonceFromToolText(typed); nonce != "" {
			return nonce
		}
		var nested any
		if json.Unmarshal([]byte(typed), &nested) == nil {
			return nonceFromStructuredToolPrompt(nested, depth+1)
		}
	case []any:
		for _, item := range typed {
			if nonce := nonceFromStructuredToolPrompt(item, depth+1); nonce != "" {
				return nonce
			}
		}
	case map[string]any:
		for _, item := range typed {
			if nonce := nonceFromStructuredToolPrompt(item, depth+1); nonce != "" {
				return nonce
			}
		}
	}
	return ""
}

func nonceFromToolText(value string) string {
	const prefix = `<GWR_TOOL_CALLS nonce="`
	start := strings.Index(value, prefix)
	if start < 0 {
		return ""
	}
	rest := value[start+len(prefix):]
	end := strings.Index(rest, `">`)
	if end <= 0 {
		return ""
	}
	return rest[:end]
}
