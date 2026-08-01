package internal

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"gemini-web-runtime/internal/domain"
)

func TestStreamRouteWritesAndFlushesCanonicalSSEEvents(t *testing.T) {
	service, calls := testAPIRuntimeService(t)
	routes, err := NewRoutes(service)
	if err != nil {
		t.Fatal(err)
	}
	canonicalRequest := apiGenerateRequest()
	canonicalRequest.Options.Stream = true
	body, err := json.Marshal(canonicalRequest)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, canonicalGenerateStreamPath, bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	writer := newFlushingRecorder()
	routes.ServeHTTP(writer, request)
	if writer.Code != http.StatusOK || !strings.HasPrefix(writer.Header().Get("Content-Type"), "text/event-stream") || writer.flushes < 2 {
		t.Fatalf("status=%d content_type=%q flushes=%d", writer.Code, writer.Header().Get("Content-Type"), writer.flushes)
	}
	if *calls != 1 {
		t.Fatalf("reverse transport calls = %d, want 1", *calls)
	}
	stream := writer.Body.String()
	for _, eventName := range []string{"response.started", "model.resolved", "text.delta", "conversation.updated", "usage.updated", "response.completed"} {
		if !strings.Contains(stream, "event: "+eventName+"\n") {
			t.Fatalf("missing SSE event %q in %q", eventName, stream)
		}
	}
	if !strings.Contains(stream, `"engine":"gemini_web_reverse"`) || !strings.Contains(stream, `"delta":"answer"`) {
		t.Fatalf("canonical SSE payload = %q", stream)
	}
}

func TestStreamRouteRejectsNonStreamingCanonicalRequestBeforeSSE(t *testing.T) {
	service, calls := testAPIRuntimeService(t)
	routes, err := NewRoutes(service)
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(apiGenerateRequest())
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, canonicalGenerateStreamPath, bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	writer := newFlushingRecorder()
	routes.ServeHTTP(writer, request)
	if writer.Code != http.StatusBadRequest || *calls != 0 {
		t.Fatalf("status=%d calls=%d body=%q", writer.Code, *calls, writer.Body.String())
	}
}

func TestCancelRouteDoesNotReportSuccessForAnInactiveRequest(t *testing.T) {
	service, _ := testAPIRuntimeService(t)
	routes, err := NewRoutes(service)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, canonicalRequestPrefix+"not-active"+canonicalCancelSuffix, nil)
	writer := httptest.NewRecorder()
	routes.ServeHTTP(writer, request)
	if writer.Code != http.StatusNotFound {
		t.Fatalf("status=%d body=%q", writer.Code, writer.Body.String())
	}
}

func TestSSEHeartbeatIsACommentAndNotACanonicalModelEvent(t *testing.T) {
	var output bytes.Buffer
	flusher := &bufferFlusher{Buffer: &output}
	if err := writeSSEHeartbeat(&output, flusher); err != nil {
		t.Fatal(err)
	}
	if output.String() != ": heartbeat\n\n" || flusher.flushes != 1 || strings.Contains(output.String(), string(domain.EventTextDelta)) {
		t.Fatalf("heartbeat output=%q flushes=%d", output.String(), flusher.flushes)
	}
}

func TestRoutesRejectNegativeHeartbeatInterval(t *testing.T) {
	service, _ := testAPIRuntimeService(t)
	if _, err := NewRoutes(service, RoutesConfig{HeartbeatInterval: -time.Second}); err == nil {
		t.Fatal("NewRoutes must reject a negative heartbeat interval")
	}
}

type flushingRecorder struct {
	*httptest.ResponseRecorder
	flushes int
}

func newFlushingRecorder() *flushingRecorder {
	return &flushingRecorder{ResponseRecorder: httptest.NewRecorder()}
}

func (r *flushingRecorder) Flush() {
	r.flushes++
}

type bufferFlusher struct {
	*bytes.Buffer
	flushes int
}

func (f *bufferFlusher) Flush() {
	f.flushes++
}
