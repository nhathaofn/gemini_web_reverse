// Package models owns reverse-discovered, account-scoped model facts. It does
// not contain a static model catalog or an alternate inference provider.
package models

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gemini-web-runtime/internal/domain"
)

const defaultRegistryTTL = 30 * time.Minute

// RegistryConfig controls only snapshot freshness. It has no default model,
// endpoint, or provider setting.
type RegistryConfig struct {
	TTL time.Duration
	Now func() time.Time
}

// AccountSnapshot is an immutable last-known-good model discovery result for
// one Gemini Web account. Models returns a defensive copy so callers cannot
// mutate the atomically published state.
type AccountSnapshot struct {
	accountID  string
	models     []domain.ModelRecord
	updatedAt  time.Time
	expiresAt  time.Time
	generation uint64
}

func (s AccountSnapshot) AccountID() string { return s.accountID }

func (s AccountSnapshot) Models() []domain.ModelRecord {
	return append([]domain.ModelRecord(nil), s.models...)
}

func (s AccountSnapshot) UpdatedAt() time.Time { return s.updatedAt }

func (s AccountSnapshot) ExpiresAt() time.Time { return s.expiresAt }

func (s AccountSnapshot) Generation() uint64 { return s.generation }

func (s AccountSnapshot) usableAt(now time.Time) bool {
	return !s.expiresAt.IsZero() && now.Before(s.expiresAt)
}

func (AccountSnapshot) String() string { return "models.AccountSnapshot" }

type accountStore struct {
	snapshot atomic.Pointer[AccountSnapshot]
}

// Registry stores one atomic snapshot per configured reverse account. Its map
// is protected only while entries are created/read; a request then holds its
// own immutable snapshot while a refresh publishes a newer one.
type Registry struct {
	ttl        time.Duration
	now        func() time.Time
	mu         sync.RWMutex
	accounts   map[string]*accountStore
	generation atomic.Uint64
}

func NewRegistry(config RegistryConfig) (*Registry, error) {
	ttl := config.TTL
	if ttl == 0 {
		ttl = defaultRegistryTTL
	}
	if ttl <= 0 {
		return nil, fmt.Errorf("model registry TTL must be positive")
	}
	now := config.Now
	if now == nil {
		now = time.Now
	}
	return &Registry{
		ttl:      ttl,
		now:      now,
		accounts: make(map[string]*accountStore),
	}, nil
}

// EnsureAccount creates storage for a configured Gemini Web account. It is
// idempotent and does not invent any model record.
func (r *Registry) EnsureAccount(accountID string) error {
	if r == nil {
		return fmt.Errorf("model registry is required")
	}
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return fmt.Errorf("model registry account ID is required")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, found := r.accounts[accountID]; !found {
		r.accounts[accountID] = &accountStore{}
	}
	return nil
}

// Publish replaces one account's usable snapshot only when discovery supplied
// at least one valid model. Empty/failed discovery therefore retains the
// previous last-known-good snapshot rather than erasing it.
func (r *Registry) Publish(accountID string, records []domain.ModelRecord) (*AccountSnapshot, bool, error) {
	if r == nil {
		return nil, false, fmt.Errorf("model registry is required")
	}
	accountID = strings.TrimSpace(accountID)
	if err := r.EnsureAccount(accountID); err != nil {
		return nil, false, err
	}
	normalized, err := normalizeDiscoveredModels(accountID, records, r.now())
	if err != nil {
		return nil, false, err
	}
	store, _ := r.accountStore(accountID)
	if len(normalized) == 0 {
		return store.snapshot.Load(), false, nil
	}
	now := r.now().UTC()
	snapshot := &AccountSnapshot{
		accountID:  accountID,
		models:     normalized,
		updatedAt:  now,
		expiresAt:  now.Add(r.ttl),
		generation: r.generation.Add(1),
	}
	store.snapshot.Store(snapshot)
	return snapshot, true, nil
}

// Snapshot returns a usable model snapshot only. LastKnownGood can be used by
// operations/refresh logic to inspect a retained but expired snapshot without
// making it eligible for routing.
func (r *Registry) Snapshot(accountID string) (*AccountSnapshot, bool) {
	store, found := r.accountStore(strings.TrimSpace(accountID))
	if !found {
		return nil, false
	}
	snapshot := store.snapshot.Load()
	if snapshot == nil || !snapshot.usableAt(r.now()) {
		return nil, false
	}
	return snapshot, true
}

func (r *Registry) LastKnownGood(accountID string) (*AccountSnapshot, bool) {
	store, found := r.accountStore(strings.TrimSpace(accountID))
	if !found {
		return nil, false
	}
	snapshot := store.snapshot.Load()
	return snapshot, snapshot != nil
}

func (r *Registry) Models(accountID string) []domain.ModelRecord {
	snapshot, found := r.Snapshot(accountID)
	if !found {
		return nil
	}
	return snapshot.Models()
}

// List emits account/model sorted public model facts. There is no hidden
// source order that can become a routing priority.
func (r *Registry) List() []domain.ModelRecord {
	accountIDs := r.AccountIDs()
	all := make([]domain.ModelRecord, 0)
	for _, accountID := range accountIDs {
		all = append(all, r.Models(accountID)...)
	}
	sort.Slice(all, func(left, right int) bool {
		if all[left].AccountID != all[right].AccountID {
			return all[left].AccountID < all[right].AccountID
		}
		return all[left].ID < all[right].ID
	})
	return all
}

func (r *Registry) AccountIDs() []string {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	accountIDs := make([]string, 0, len(r.accounts))
	for accountID := range r.accounts {
		accountIDs = append(accountIDs, accountID)
	}
	r.mu.RUnlock()
	sort.Strings(accountIDs)
	return accountIDs
}

func (r *Registry) accountStore(accountID string) (*accountStore, bool) {
	if r == nil {
		return nil, false
	}
	r.mu.RLock()
	store, found := r.accounts[accountID]
	r.mu.RUnlock()
	return store, found
}
