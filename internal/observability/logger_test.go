package observability

import (
	"bytes"
	"encoding/json"
	"log"
	"strings"
	"testing"
	"time"

	"gemini-web-runtime/internal/domain"
)

func TestLoggerEmitsOnlyFixedStructuredRequestFields(t *testing.T) {
	var output bytes.Buffer
	logger, err := NewLogger(LoggerConfig{
		Sink:        log.New(&output, "", 0),
		Level:       "info",
		Environment: "development",
		InstanceID:  "gwr-test-01",
		Now:         func() time.Time { return time.Date(2026, 7, 31, 12, 0, 0, 0, time.UTC) },
	})
	if err != nil {
		t.Fatal(err)
	}
	logger.Request(RequestLog{
		RequestID:        "req-01",
		AccountID:        "primary",
		RequestedModel:   "auto",
		ResolvedModel:    "gemini-fixture",
		ProtocolProfile:  "gemini_web_reverse_v1",
		Stream:           true,
		Outcome:          RequestOutcomeFailure,
		Latency:          1500 * time.Millisecond,
		UpstreamAttempts: 2,
		ErrorCode:        domain.ErrorUpstreamTimeout,
	})
	line := strings.TrimSpace(output.String())
	var record map[string]any
	if err := json.Unmarshal([]byte(line), &record); err != nil {
		t.Fatalf("structured log = %q, error=%v", line, err)
	}
	for key, want := range map[string]string{
		"request_id":       "req-01",
		"engine":           "gemini_web_reverse",
		"instance_id":      "gwr-test-01",
		"account_id":       "primary",
		"requested_model":  "auto",
		"resolved_model":   "gemini-fixture",
		"protocol_profile": "gemini_web_reverse_v1",
		"status":           "failure",
		"error_code":       "upstream_timeout",
	} {
		if got, _ := record[key].(string); got != want {
			t.Fatalf("log field %q = %q, want %q", key, got, want)
		}
	}
	for _, forbidden := range []string{"prompt", "body", "cookie", "authorization", "session", "xsrf", "sapisid"} {
		if _, found := record[forbidden]; found {
			t.Fatalf("forbidden log field %q in %#v", forbidden, record)
		}
	}
}

func TestLoggerAddsOnlySafeConfiguredInstanceID(t *testing.T) {
	var output bytes.Buffer
	logger, err := NewLogger(LoggerConfig{Sink: log.New(&output, "", 0), Level: "info", Environment: "development", InstanceID: "unsafe instance"})
	if err != nil {
		t.Fatal(err)
	}
	logger.Lifecycle(LifecycleLog{Event: LifecycleRuntimeInitialized, Status: "initialized"})
	if strings.Contains(output.String(), "unsafe instance") {
		t.Fatalf("unsafe instance id leaked into log: %q", output.String())
	}
}

func TestLoggerFiltersAndRejectsUnsafeDebugEnvironment(t *testing.T) {
	if _, err := NewLogger(LoggerConfig{Level: "debug", Environment: "production"}); err == nil {
		t.Fatal("production debug logger unexpectedly succeeded")
	}
	var output bytes.Buffer
	logger, err := NewLogger(LoggerConfig{Sink: log.New(&output, "", 0), Level: "error", Environment: "production"})
	if err != nil {
		t.Fatal(err)
	}
	logger.Lifecycle(LifecycleLog{Event: LifecycleRuntimeInitialized, Status: "initialized", Count: 1})
	if output.Len() != 0 {
		t.Fatalf("info lifecycle event bypassed error filter: %q", output.String())
	}
}

func TestLoggerKeepsRequiredZeroValueRequestFieldsAndRejectsUnsafeIdentifiers(t *testing.T) {
	var output bytes.Buffer
	logger, err := NewLogger(LoggerConfig{Sink: log.New(&output, "", 0), Level: "info", Environment: "development"})
	if err != nil {
		t.Fatal(err)
	}
	logger.Request(RequestLog{
		RequestID:       "request containing a secret",
		RequestedModel:  "model containing a prompt",
		ProtocolProfile: "gemini_web_reverse_v1",
		Outcome:         RequestOutcomeSuccess,
	})
	line := output.String()
	var record map[string]any
	if err := json.Unmarshal([]byte(line), &record); err != nil {
		t.Fatalf("structured log = %q, error=%v", line, err)
	}
	for _, key := range []string{"request_id", "account_id", "requested_model", "resolved_model", "protocol_profile", "stream", "status", "latency_ms", "upstream_attempts"} {
		if _, found := record[key]; !found {
			t.Fatalf("required request field %q missing from %#v", key, record)
		}
	}
	if record["request_id"] != "invalid" || record["requested_model"] != "invalid" || strings.Contains(line, "secret") || strings.Contains(line, "prompt") {
		t.Fatalf("unsafe identifier leaked into %q", line)
	}
}

func TestLoggerOwnsJSONShapeWhenCallerSinkHasPrefix(t *testing.T) {
	var output bytes.Buffer
	logger, err := NewLogger(LoggerConfig{
		Sink:        log.New(&output, "untrusted-prefix ", log.LstdFlags),
		Level:       "info",
		Environment: "development",
	})
	if err != nil {
		t.Fatal(err)
	}
	logger.Lifecycle(LifecycleLog{Event: LifecycleStartupBlocked, Status: "failed", ErrorCode: domain.ErrorInternal})
	var record map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(output.String())), &record); err != nil {
		t.Fatalf("prefixed sink corrupted JSON record %q: %v", output.String(), err)
	}
	if record["engine"] != "gemini_web_reverse" || record["event"] != string(LifecycleStartupBlocked) {
		t.Fatalf("startup record = %#v", record)
	}
}
