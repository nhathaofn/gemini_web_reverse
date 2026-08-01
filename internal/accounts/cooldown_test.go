package accounts

import (
	"testing"
	"time"
)

func TestCooldownUsesCappedExponentialBackoff(t *testing.T) {
	cooldown, err := NewCooldown(CooldownPolicy{
		Initial: time.Second,
		Maximum: 4 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_700_000_000, 0)
	for index, expected := range []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 4 * time.Second} {
		until := cooldown.Activate(now)
		if got := until.Sub(now); got != expected {
			t.Fatalf("attempt %d cooldown = %s, want %s", index+1, got, expected)
		}
	}
	if !cooldown.IsActive(now) {
		t.Fatal("cooldown should be active at activation time")
	}
	cooldown.Reset()
	if cooldown.IsActive(now) || cooldown.Snapshot().Failures != 0 {
		t.Fatal("Reset() did not clear cooldown")
	}
}
