// Package accounts implements account selection and bounded use of only
// Gemini Web reverse accounts. It contains no alternate inference provider.
package accounts

import (
	"sync"
	"time"

	"gemini-web-runtime/internal/domain"
)

// HealthSnapshot is safe for routing and redacted operational reporting.
// LastErrorCode is a canonical code only; raw upstream errors stay out of
// account state to prevent secret leakage.
type HealthSnapshot struct {
	Status        domain.AccountStatus
	LastErrorCode domain.ErrorCode
	LastErrorAt   time.Time
	UpdatedAt     time.Time
}

// Health serializes account-state transitions independently of credential or
// session snapshots.
type Health struct {
	mu       sync.RWMutex
	snapshot HealthSnapshot
}

func NewHealth(now time.Time) *Health {
	return &Health{snapshot: HealthSnapshot{
		Status:    domain.AccountInitializing,
		UpdatedAt: now.UTC(),
	}}
}

func (h *Health) Snapshot() HealthSnapshot {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.snapshot
}

func (h *Health) MarkReady(now time.Time) {
	h.set(domain.AccountReady, "", now)
}

func (h *Health) MarkDegraded(code domain.ErrorCode, now time.Time) {
	h.set(domain.AccountDegraded, code, now)
}

func (h *Health) MarkUnhealthy(code domain.ErrorCode, now time.Time) {
	h.set(domain.AccountUnhealthy, code, now)
}

func (h *Health) MarkCooldown(code domain.ErrorCode, now time.Time) {
	h.set(domain.AccountCooldown, code, now)
}

func (h *Health) MarkInitializing(now time.Time) {
	h.set(domain.AccountInitializing, "", now)
}

func (h *Health) IsReady() bool {
	return h.Snapshot().Status == domain.AccountReady
}

func (h *Health) set(status domain.AccountStatus, code domain.ErrorCode, now time.Time) {
	now = now.UTC()
	h.mu.Lock()
	defer h.mu.Unlock()
	h.snapshot.Status = status
	h.snapshot.UpdatedAt = now
	if code != "" {
		h.snapshot.LastErrorCode = code
		h.snapshot.LastErrorAt = now
	}
}
