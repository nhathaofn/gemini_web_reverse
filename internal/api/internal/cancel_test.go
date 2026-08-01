package internal

import "testing"

func TestCanonicalCancelRequestIDRequiresExactInternalPath(t *testing.T) {
	for path, want := range map[string]string{
		"/internal/v1/requests/request-1/cancel": "request-1",
		"/internal/v1/requests//cancel":          "",
		"/internal/v1/requests/request-1":        "",
		"/v1/requests/request-1/cancel":          "",
		"/internal/v1/requests/a/b/cancel":       "",
	} {
		if got := canonicalCancelRequestID(path); got != want {
			t.Fatalf("canonicalCancelRequestID(%q) = %q, want %q", path, got, want)
		}
	}
}
