package observability

import (
	"net/http"
	"testing"
)

func TestRedactHeadersProtectsCredentialBearingHeaders(t *testing.T) {
	headers := http.Header{
		"Cookie":          {"SID=not-a-real-secret"},
		"Authorization":   {"SAPISIDHASH not-a-real-secret"},
		"X-Goog-AuthUser": {"0"},
		"X-XSRF-Token":    {"not-a-real-secret"},
		"X-Service-Token": {"not-a-real-secret"},
		"Content-Type":    {"application/json"},
	}
	redacted := RedactHeaders(headers)
	for _, name := range []string{"Cookie", "Authorization", "X-Goog-AuthUser", "X-XSRF-Token", "X-Service-Token"} {
		if got := redacted.Get(name); got != Redacted {
			t.Fatalf("RedactHeaders()[%q] = %q, want %q", name, got, Redacted)
		}
	}
	if got, want := redacted.Get("Content-Type"), "application/json"; got != want {
		t.Fatalf("RedactHeaders()[Content-Type] = %q, want %q", got, want)
	}
	if got := headers.Get("Cookie"); got != "SID=not-a-real-secret" {
		t.Fatalf("RedactHeaders mutated source header: %q", got)
	}
}

func TestRedactStringMapUsesHeaderPolicy(t *testing.T) {
	redacted := RedactStringMap(map[string]string{
		"sapisidhash":  "not-a-real-secret",
		"request_id":   "req_01",
		"prompt":       "do not log this",
		"request_body": "do not log this either",
	})
	if got := redacted["sapisidhash"]; got != Redacted {
		t.Fatalf("redacted SAPISIDHASH = %q, want %q", got, Redacted)
	}
	if got := redacted["request_id"]; got != "req_01" {
		t.Fatalf("redacted request_id = %q, want req_01", got)
	}
	if got := redacted["prompt"]; got != Redacted {
		t.Fatalf("redacted prompt = %q, want %q", got, Redacted)
	}
	if got := redacted["request_body"]; got != Redacted {
		t.Fatalf("redacted request body = %q, want %q", got, Redacted)
	}
}
