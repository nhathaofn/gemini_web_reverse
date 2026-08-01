package accounts

import (
	"context"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"gemini-web-runtime/internal/domain"
)

const defaultAccountConcurrency = 1

// AccountSpec is configuration-derived, account-local reverse metadata. It is
// not part of the backend-facing canonical contract and has no credential
// value. Credential snapshots remain owned by internal/geminiweb.
type AccountSpec struct {
	ID             string
	AuthUser       string
	Proxy          string
	MaxConcurrency int
	CooldownPolicy CooldownPolicy
	Now            func() time.Time
}

// Account represents one Gemini Web reverse account. It never denotes an
// alternate provider.
type Account struct {
	id       string
	authUser string
	proxy    string

	mu       sync.Mutex
	health   *Health
	cooldown *Cooldown
	limiter  *Limiter
}

func NewAccount(spec AccountSpec) (*Account, error) {
	id := strings.TrimSpace(spec.ID)
	if id == "" {
		return nil, fmt.Errorf("account ID is required")
	}
	if err := validateAccountAuthUser(spec.AuthUser); err != nil {
		return nil, err
	}
	proxy, err := validateAccountProxy(spec.Proxy)
	if err != nil {
		return nil, err
	}
	capacity := spec.MaxConcurrency
	if capacity == 0 {
		capacity = defaultAccountConcurrency
	}
	limiter, err := NewLimiter(capacity)
	if err != nil {
		return nil, err
	}
	policy := spec.CooldownPolicy
	if policy.Initial == 0 && policy.Maximum == 0 {
		policy = DefaultCooldownPolicy()
	}
	cooldown, err := NewCooldown(policy)
	if err != nil {
		return nil, err
	}
	now := spec.Now
	if now == nil {
		now = time.Now
	}
	return &Account{
		id:       id,
		authUser: strings.TrimSpace(spec.AuthUser),
		proxy:    proxy,
		health:   NewHealth(now()),
		cooldown: cooldown,
		limiter:  limiter,
	}, nil
}

func (a *Account) ID() string { return a.id }

func (a *Account) Health() HealthSnapshot { return a.health.Snapshot() }

func (a *Account) Cooldown() CooldownSnapshot { return a.cooldown.Snapshot() }

func (a *Account) ActiveRequests() int { return a.limiter.Active() }

func (a *Account) MaxConcurrency() int { return a.limiter.Capacity() }

// Acquire reserves only this account's bounded reverse capacity. The canonical
// runtime selects an account, acquires this semaphore, then resolves the
// account-scoped model; no provider fallback is attempted when it is full.
func (a *Account) Acquire(ctx context.Context) (func(), error) {
	return a.limiter.Acquire(ctx)
}

func (a *Account) MarkReady(now time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cooldown.Reset()
	a.health.MarkReady(now)
}

func (a *Account) MarkInitializing(now time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cooldown.Reset()
	a.health.MarkInitializing(now)
}

func (a *Account) MarkDegraded(code domain.ErrorCode, now time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.health.MarkDegraded(code, now)
}

func (a *Account) MarkUnhealthy(code domain.ErrorCode, now time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cooldown.Reset()
	a.health.MarkUnhealthy(code, now)
}

// MarkCooldown applies capped exponential backoff after a rate-limit or
// forbidden response. The account cannot be silently replaced for a sticky
// conversation; the selector will report unavailability instead.
func (a *Account) MarkCooldown(code domain.ErrorCode, now time.Time) time.Time {
	a.mu.Lock()
	defer a.mu.Unlock()
	until := a.cooldown.Activate(now)
	a.health.MarkCooldown(code, now)
	return until
}

func (a *Account) Summary(now time.Time) domain.AccountSummary {
	_ = a.eligible(now)
	return domain.AccountSummary{
		ID:             a.id,
		Status:         a.health.Snapshot().Status,
		ActiveRequests: a.limiter.Active(),
	}
}

// eligible refreshes a completed cooldown to ready. It does not resurrect a
// degraded or unhealthy account: those states require an explicit successful
// session/transport health transition.
func (a *Account) eligible(now time.Time) bool {
	a.mu.Lock()
	defer a.mu.Unlock()

	snapshot := a.health.Snapshot()
	if snapshot.Status == domain.AccountCooldown {
		if a.cooldown.IsActive(now) {
			return false
		}
		a.health.MarkReady(now)
		return true
	}
	return snapshot.Status == domain.AccountReady && !a.cooldown.IsActive(now)
}

// accountAuthUser and accountProxy are intentionally package-private. The
// eventual reverse client is built by geminiweb from account configuration and
// does not expose either value through API/observability layers.
func (a *Account) accountAuthUser() string { return a.authUser }

func (a *Account) accountProxy() string { return a.proxy }

func validateAccountAuthUser(value string) error {
	value = strings.TrimSpace(value)
	for _, char := range value {
		if char < '0' || char > '9' {
			return fmt.Errorf("account auth_user must be decimal")
		}
	}
	return nil
}

func validateAccountProxy(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Fragment != "" {
		return "", fmt.Errorf("account proxy must be an http or https URL")
	}
	return parsed.String(), nil
}

// Pool supports safe replacement/removal. An in-flight request keeps its
// selected Account pointer and limiter reservation, while a replacement only
// affects future selections.
type Pool struct {
	mu       sync.RWMutex
	accounts map[string]*Account
	now      func() time.Time
}

func NewPool(now func() time.Time) *Pool {
	if now == nil {
		now = time.Now
	}
	return &Pool{
		accounts: make(map[string]*Account),
		now:      now,
	}
}

func (p *Pool) Add(spec AccountSpec) (*Account, error) {
	if spec.Now == nil {
		spec.Now = p.now
	}
	account, err := NewAccount(spec)
	if err != nil {
		return nil, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, exists := p.accounts[account.ID()]; exists {
		return nil, fmt.Errorf("account already exists")
	}
	p.accounts[account.ID()] = account
	return account, nil
}

// Reload atomically replaces the account used by future selections. Existing
// requests retain the old immutable configuration/limiter reference until they
// release it.
func (p *Pool) Reload(spec AccountSpec) (*Account, error) {
	if spec.Now == nil {
		spec.Now = p.now
	}
	account, err := NewAccount(spec)
	if err != nil {
		return nil, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.accounts[account.ID()] = account
	return account, nil
}

func (p *Pool) Remove(accountID string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, exists := p.accounts[accountID]; !exists {
		return false
	}
	delete(p.accounts, accountID)
	return true
}

func (p *Pool) Get(accountID string) (*Account, bool) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	account, found := p.accounts[accountID]
	return account, found
}

func (p *Pool) Summaries(now time.Time) []domain.AccountSummary {
	accounts := p.snapshotAccounts()
	summaries := make([]domain.AccountSummary, 0, len(accounts))
	for _, account := range accounts {
		summaries = append(summaries, account.Summary(now))
	}
	sort.Slice(summaries, func(left, right int) bool { return summaries[left].ID < summaries[right].ID })
	return summaries
}

// MaximumCooldownRemaining returns the largest remaining reverse-account
// cooldown as an aggregate safe metric input. It intentionally exposes no
// account ID, credential, session, upstream body, or error detail.
func (p *Pool) MaximumCooldownRemaining(now time.Time) time.Duration {
	accounts := p.snapshotAccounts()
	maximum := time.Duration(0)
	for _, account := range accounts {
		if account == nil {
			continue
		}
		remaining := account.cooldown.Remaining(now)
		if remaining > maximum {
			maximum = remaining
		}
	}
	return maximum
}

func (p *Pool) snapshotAccounts() []*Account {
	p.mu.RLock()
	defer p.mu.RUnlock()
	accounts := make([]*Account, 0, len(p.accounts))
	for _, account := range p.accounts {
		accounts = append(accounts, account)
	}
	return accounts
}
