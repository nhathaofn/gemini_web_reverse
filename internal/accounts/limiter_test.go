package accounts

import (
	"context"
	"testing"
)

func TestLimiterIsBoundedAndReleaseIsIdempotent(t *testing.T) {
	limiter, err := NewLimiter(1)
	if err != nil {
		t.Fatal(err)
	}
	release, err := limiter.Acquire(context.Background())
	if err != nil {
		t.Fatalf("Acquire() error = %v", err)
	}
	if got, want := limiter.Active(), 1; got != want {
		t.Fatalf("Active() = %d, want %d", got, want)
	}

	blocked, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := limiter.Acquire(blocked); err == nil {
		t.Fatal("Acquire() with canceled context = nil error")
	}

	release()
	release()
	if got, want := limiter.Active(), 0; got != want {
		t.Fatalf("Active() after release = %d, want %d", got, want)
	}
}
