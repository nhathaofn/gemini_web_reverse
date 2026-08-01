package domain

import (
	"errors"
	"testing"
)

func TestEventLifecycleAcceptsCanonicalDynamicStream(t *testing.T) {
	requestID := "req_01"
	started := NewEvent(1, requestID, EventResponseStarted)
	resolved := NewEvent(2, requestID, EventModelResolved)
	resolved.Model = &ResolvedModel{ID: "gemini-web-model", AccountID: "primary"}
	text := NewEvent(3, requestID, EventTextDelta)
	text.TextDelta = "Xin chào"
	completed := NewEvent(4, requestID, EventResponseCompleted)
	completed.FinishReason = "stop"

	if err := ValidateEventLifecycle([]Event{started, resolved, text, completed}, true); err != nil {
		t.Fatalf("ValidateEventLifecycle() error = %v", err)
	}
}

func TestEventLifecycleRejectsTextBeforeRequiredModelResolution(t *testing.T) {
	started := NewEvent(1, "req_01", EventResponseStarted)
	text := NewEvent(2, "req_01", EventTextDelta)
	text.TextDelta = "unexpected"
	completed := NewEvent(3, "req_01", EventResponseCompleted)

	err := ValidateEventLifecycle([]Event{started, text, completed}, true)
	var validationErr *RequestValidationError
	if !errors.As(err, &validationErr) {
		t.Fatalf("ValidateEventLifecycle() error = %v, want RequestValidationError", err)
	}
}

func TestEventLifecycleRejectsToolCallBeforeRequiredModelResolution(t *testing.T) {
	started := NewEvent(1, "req_01", EventResponseStarted)
	tool := NewEvent(2, "req_01", EventToolCallDetected)
	tool.ToolCall = &ToolCall{Name: "search_documents", Arguments: []byte(`{"query":"x"}`)}
	completed := NewEvent(3, "req_01", EventResponseCompleted)

	err := ValidateEventLifecycle([]Event{started, tool, completed}, true)
	var validationErr *RequestValidationError
	if !errors.As(err, &validationErr) {
		t.Fatalf("ValidateEventLifecycle() error = %v, want RequestValidationError", err)
	}
}

func TestEventLifecycleRejectsMultipleTerminalEvents(t *testing.T) {
	started := NewEvent(1, "req_01", EventResponseStarted)
	completed := NewEvent(2, "req_01", EventResponseCompleted)
	failed := NewEvent(3, "req_01", EventResponseFailed)
	failed.Error = ptrRuntimeError(NewRuntimeError(ErrorInternal, "unexpected", "req_01"))

	err := ValidateEventLifecycle([]Event{started, completed, failed}, false)
	var validationErr *RequestValidationError
	if !errors.As(err, &validationErr) {
		t.Fatalf("ValidateEventLifecycle() error = %v, want RequestValidationError", err)
	}
}

func TestEventLifecycleRejectsModelResolutionAfterOutput(t *testing.T) {
	started := NewEvent(1, "req_01", EventResponseStarted)
	text := NewEvent(2, "req_01", EventTextDelta)
	text.TextDelta = "already emitted"
	resolved := NewEvent(3, "req_01", EventModelResolved)
	resolved.Model = &ResolvedModel{ID: "gemini-web-model"}
	completed := NewEvent(4, "req_01", EventResponseCompleted)

	err := ValidateEventLifecycle([]Event{started, text, resolved, completed}, false)
	var validationErr *RequestValidationError
	if !errors.As(err, &validationErr) {
		t.Fatalf("ValidateEventLifecycle() error = %v, want RequestValidationError", err)
	}
}

func TestEventLifecycleRejectsRequestIDChange(t *testing.T) {
	started := NewEvent(1, "req_01", EventResponseStarted)
	completed := NewEvent(2, "req_02", EventResponseCompleted)

	err := ValidateEventLifecycle([]Event{started, completed}, false)
	var validationErr *RequestValidationError
	if !errors.As(err, &validationErr) {
		t.Fatalf("ValidateEventLifecycle() error = %v, want RequestValidationError", err)
	}
}

func TestEventRejectsAnotherEngine(t *testing.T) {
	event := NewEvent(1, "req_01", EventResponseStarted)
	event.Engine = Engine("another_engine")

	err := event.Validate()
	var validationErr *RequestValidationError
	if !errors.As(err, &validationErr) {
		t.Fatalf("Event.Validate() error = %v, want RequestValidationError", err)
	}
}

func TestRuntimeErrorUsesFixedEngineAndKnownCode(t *testing.T) {
	runtimeErr := NewRuntimeError(ErrorUpstreamProtocolChanged, "profile mismatch", "req_01")
	if err := runtimeErr.Validate(); err != nil {
		t.Fatalf("RuntimeError.Validate() error = %v", err)
	}
	if runtimeErr.Engine != EngineGeminiWebReverse {
		t.Fatalf("error engine = %q, want %q", runtimeErr.Engine, EngineGeminiWebReverse)
	}
}

func ptrRuntimeError(value RuntimeError) *RuntimeError {
	return &value
}
