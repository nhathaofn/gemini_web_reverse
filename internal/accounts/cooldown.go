package accounts

import (
	"fmt"
	"sync"
	"time"
)

// CooldownPolicy is deliberately account-scoped. It governs only Gemini Web
// reverse retries after upstream rate/forbidden signals; it is not user quota.
type CooldownPolicy struct {
	Initial time.Duration
	Maximum time.Duration
}

func DefaultCooldownPolicy() CooldownPolicy {
	return CooldownPolicy{
		Initial: 30 * time.Second,
		Maximum: 15 * time.Minute,
	}
}

func (p CooldownPolicy) Validate() error {
	if p.Initial <= 0 {
		return fmt.Errorf("cooldown initial duration must be positive")
	}
	if p.Maximum < p.Initial {
		return fmt.Errorf("cooldown maximum must be at least the initial duration")
	}
	return nil
}

// CooldownSnapshot contains no raw upstream response details.
type CooldownSnapshot struct {
	Until    time.Time
	Failures int
}

// Cooldown implements capped exponential backoff. A successful reverse
// request resets it through Reset; a selector excludes it while active.
type Cooldown struct {
	mu       sync.RWMutex
	policy   CooldownPolicy
	snapshot CooldownSnapshot
}

func NewCooldown(policy CooldownPolicy) (*Cooldown, error) {
	if err := policy.Validate(); err != nil {
		return nil, err
	}
	return &Cooldown{policy: policy}, nil
}

// Activate increments the consecutive failure count and returns the point at
// which this account becomes eligible for selection again.
func (c *Cooldown) Activate(now time.Time) time.Time {
	now = now.UTC()
	c.mu.Lock()
	defer c.mu.Unlock()

	c.snapshot.Failures++
	delay := c.policy.Initial
	for step := 1; step < c.snapshot.Failures && delay < c.policy.Maximum; step++ {
		if delay > c.policy.Maximum/2 {
			delay = c.policy.Maximum
			break
		}
		delay *= 2
	}
	if delay > c.policy.Maximum {
		delay = c.policy.Maximum
	}
	c.snapshot.Until = now.Add(delay)
	return c.snapshot.Until
}

func (c *Cooldown) IsActive(now time.Time) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.snapshot.Until.After(now.UTC())
}

func (c *Cooldown) Remaining(now time.Time) time.Duration {
	c.mu.RLock()
	defer c.mu.RUnlock()
	remaining := c.snapshot.Until.Sub(now.UTC())
	if remaining < 0 {
		return 0
	}
	return remaining
}

func (c *Cooldown) Snapshot() CooldownSnapshot {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.snapshot
}

func (c *Cooldown) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.snapshot = CooldownSnapshot{}
}
