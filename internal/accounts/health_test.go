package accounts

import (
	"testing"
	"time"

	"gemini-web-runtime/internal/domain"
)

func TestHealthTransitionsRetainOnlyCanonicalErrorData(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	health := NewHealth(now)
	if got, want := health.Snapshot().Status, domain.AccountInitializing; got != want {
		t.Fatalf("initial status = %q, want %q", got, want)
	}
	health.MarkDegraded(domain.ErrorUpstreamForbidden, now.Add(time.Minute))
	snapshot := health.Snapshot()
	if got, want := snapshot.Status, domain.AccountDegraded; got != want {
		t.Fatalf("status = %q, want %q", got, want)
	}
	if got, want := snapshot.LastErrorCode, domain.ErrorUpstreamForbidden; got != want {
		t.Fatalf("error code = %q, want %q", got, want)
	}
	health.MarkReady(now.Add(2 * time.Minute))
	if !health.IsReady() {
		t.Fatal("MarkReady() did not make account ready")
	}
}
