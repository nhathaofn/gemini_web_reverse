package geminiweb

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gemini-web-runtime/internal/domain"
	"gemini-web-runtime/internal/geminiweb/protocol"
)

const defaultSessionTTL = 30 * time.Minute

// SessionHooks connect private-session lifecycle to account health without
// creating a dependency from geminiweb to accounts or an open provider layer.
type SessionHooks struct {
	// OnModels receives only secret-free, account-scoped discovery records from
	// a freshly published session. The composition root sends them to the
	// dynamic model registry; it cannot inspect the session's private fields.
	OnModels    func(accountID string, records []domain.ModelRecord)
	OnReady     func()
	OnDegraded  func(domain.ErrorCode)
	OnUnhealthy func(domain.ErrorCode)
	// OnRefreshResult carries only a boolean outcome. It never receives a
	// private bootstrap body, credential snapshot, session field, or raw
	// transport error.
	OnRefreshResult func(success bool)
	// OnCredentialRotated is invoked only when a concrete in-memory Gemini Web
	// credential rotation actually changes the snapshot.
	OnCredentialRotated func()
}

type SessionManagerConfig struct {
	AccountID           string
	TTL                 time.Duration
	RefreshBeforeExpiry time.Duration
	// BuildLabelOverride is an operator emergency override for an already
	// successfully parsed bootstrap. It is deliberately private to geminiweb.
	BuildLabelOverride string
	Now                func() time.Time
	Hooks              SessionHooks
}

// SessionManager owns one account's bootstrap/refresh loop. It has one
// concrete Gemini Web Client and no inference fallback path.
type SessionManager struct {
	client              *Client
	accountID           string
	ttl                 time.Duration
	refreshBeforeExpiry time.Duration
	buildLabelOverride  string
	now                 func() time.Time
	hooks               SessionHooks
	store               SessionStore

	refreshMu   sync.Mutex
	lifecycleMu sync.Mutex
	closeOnce   sync.Once
	stop        chan struct{}
	done        chan struct{}
	runCancel   context.CancelFunc
	runID       uint64
	starting    bool
	started     atomic.Bool
	closed      atomic.Bool
}

func NewSessionManager(client *Client, config SessionManagerConfig) (*SessionManager, error) {
	if client == nil {
		return nil, fmt.Errorf("session manager client is required")
	}
	if config.AccountID == "" || config.AccountID != client.AccountID() {
		return nil, fmt.Errorf("session manager account ID must match client")
	}
	ttl := config.TTL
	if ttl == 0 {
		ttl = defaultSessionTTL
	}
	if ttl <= 0 {
		return nil, fmt.Errorf("session TTL must be positive")
	}
	refreshBeforeExpiry := config.RefreshBeforeExpiry
	if refreshBeforeExpiry == 0 {
		refreshBeforeExpiry = 5 * time.Minute
	}
	if refreshBeforeExpiry <= 0 || refreshBeforeExpiry >= ttl {
		return nil, fmt.Errorf("session refresh-before-expiry must be positive and below TTL")
	}
	buildLabelOverride := strings.TrimSpace(config.BuildLabelOverride)
	if buildLabelOverride != config.BuildLabelOverride || len(buildLabelOverride) > 256 || containsControlCharacter(buildLabelOverride) {
		return nil, fmt.Errorf("session build label override is invalid")
	}
	now := config.Now
	if now == nil {
		now = time.Now
	}
	return &SessionManager{
		client:              client,
		accountID:           config.AccountID,
		ttl:                 ttl,
		refreshBeforeExpiry: refreshBeforeExpiry,
		buildLabelOverride:  buildLabelOverride,
		now:                 now,
		hooks:               config.Hooks,
		stop:                make(chan struct{}),
		done:                make(chan struct{}),
	}, nil
}

func (m *SessionManager) Snapshot() (*SessionSnapshot, bool) { return m.store.Snapshot() }

// Clear removes only the current in-memory session snapshot. The refresh loop
// remains reusable for a later temporary handoff.
func (m *SessionManager) Clear() { m.store.Clear() }

func (m *SessionManager) RefreshDue(now time.Time) bool {
	snapshot, found := m.store.Snapshot()
	if !found {
		return true
	}
	return !now.Before(snapshot.ExpiresAt().Add(-m.refreshBeforeExpiry))
}

// Start performs an initial bootstrap synchronously and then schedules refresh
// before TTL. Calling Close uses sync.Once and waits for the loop to exit.
func (m *SessionManager) Start(ctx context.Context) error {
	m.lifecycleMu.Lock()
	if m.closed.Load() {
		m.lifecycleMu.Unlock()
		return fmt.Errorf("session manager is closed")
	}
	if m.started.Load() {
		m.lifecycleMu.Unlock()
		return nil
	}
	if m.starting {
		m.lifecycleMu.Unlock()
		return fmt.Errorf("session manager startup is already in progress")
	}
	loopContext, cancel := context.WithCancel(ctx)
	m.runID++
	runID := m.runID
	m.starting = true
	m.runCancel = cancel
	m.lifecycleMu.Unlock()

	if err := m.Refresh(loopContext); err != nil {
		cancel()
		m.clearRunCancel(runID)
		return err
	}
	m.lifecycleMu.Lock()
	if m.closed.Load() {
		m.lifecycleMu.Unlock()
		cancel()
		m.clearRunCancel(runID)
		return fmt.Errorf("session manager is closed")
	}
	m.starting = false
	m.started.Store(true)
	m.lifecycleMu.Unlock()
	go m.refreshLoop(loopContext)
	return nil
}

// Refresh obtains a complete bootstrap snapshot. On a credential/session
// failure it first degrades the account, attempts in-memory rotation only when
// appropriate, then marks it unhealthy if no valid fresh session can commit.
func (m *SessionManager) Refresh(ctx context.Context) error {
	m.refreshMu.Lock()
	defer m.refreshMu.Unlock()

	attempt, err := m.client.bootstrap(ctx)
	if err == nil {
		err = m.publishBootstrap(attempt.data, attempt.credential)
		m.reportRefreshResult(err == nil)
		return err
	}
	code := classifySessionError(err, m.store.snapshot.Load() == nil)
	m.degraded(code)
	if shouldAttemptRotation(err) {
		if changed, rotationErr := m.client.RotateCredentials(ctx); rotationErr == nil && changed {
			if m.hooks.OnCredentialRotated != nil {
				m.hooks.OnCredentialRotated()
			}
			attempt, err = m.client.bootstrap(ctx)
			if err == nil {
				err = m.publishBootstrap(attempt.data, attempt.credential)
				m.reportRefreshResult(err == nil)
				return err
			}
			code = classifySessionError(err, m.store.snapshot.Load() == nil)
		}
	}
	m.unhealthy(code)
	m.reportRefreshResult(false)
	return &SessionError{Code: code}
}

func (m *SessionManager) reportRefreshResult(success bool) {
	if m.hooks.OnRefreshResult != nil {
		m.hooks.OnRefreshResult(success)
	}
}

func (m *SessionManager) publishBootstrap(bootstrap protocol.BootstrapData, credential *CredentialSnapshot) error {
	if credential == nil {
		m.unhealthy(domain.ErrorCredentialExpired)
		return &SessionError{Code: domain.ErrorCredentialExpired}
	}
	snapshot, err := newSessionSnapshot(m.accountID, bootstrap, credential, m.now(), m.ttl, m.buildLabelOverride)
	if err != nil {
		code := classifySessionError(err, m.store.snapshot.Load() == nil)
		m.unhealthy(code)
		return &SessionError{Code: code}
	}
	m.store.Publish(snapshot)
	if m.hooks.OnModels != nil {
		m.hooks.OnModels(m.accountID, snapshot.Models())
	}
	if m.hooks.OnReady != nil {
		m.hooks.OnReady()
	}
	return nil
}

func containsControlCharacter(value string) bool {
	for _, character := range value {
		if character < 0x20 || character == 0x7f {
			return true
		}
	}
	return false
}

func (m *SessionManager) refreshLoop(ctx context.Context) {
	defer close(m.done)
	for {
		delay := m.nextRefreshDelay(m.now())
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-m.stop:
			timer.Stop()
			return
		case <-timer.C:
			_ = m.Refresh(ctx)
		}
	}
}

func (m *SessionManager) nextRefreshDelay(now time.Time) time.Duration {
	snapshot, found := m.store.Snapshot()
	if !found {
		return 30 * time.Second
	}
	delay := snapshot.ExpiresAt().Add(-m.refreshBeforeExpiry).Sub(now)
	if delay < time.Second {
		return time.Second
	}
	return delay
}

func (m *SessionManager) Close() {
	m.closeOnce.Do(func() {
		m.closed.Store(true)
		m.lifecycleMu.Lock()
		cancel := m.runCancel
		m.lifecycleMu.Unlock()
		if cancel != nil {
			cancel()
		}
		close(m.stop)
		if m.started.Load() {
			<-m.done
		}
	})
}

func (m *SessionManager) clearRunCancel(runID uint64) {
	m.lifecycleMu.Lock()
	defer m.lifecycleMu.Unlock()
	if m.runID == runID {
		m.runCancel = nil
		m.starting = false
	}
}

func (m *SessionManager) degraded(code domain.ErrorCode) {
	if m.hooks.OnDegraded != nil {
		m.hooks.OnDegraded(code)
	}
}

func (m *SessionManager) unhealthy(code domain.ErrorCode) {
	if m.hooks.OnUnhealthy != nil {
		m.hooks.OnUnhealthy(code)
	}
}

// SessionError is safe for callers and intentionally omits raw bootstrap or
// transport content.
type SessionError struct {
	Code domain.ErrorCode
}

func (e *SessionError) Error() string { return "Gemini Web session failed: " + string(e.Code) }

func classifySessionError(err error, initial bool) domain.ErrorCode {
	var bootstrapErr *protocol.BootstrapParseError
	if errors.As(err, &bootstrapErr) {
		return domain.ErrorUpstreamProtocolChanged
	}
	var transportErr *ReverseTransportError
	if errors.As(err, &transportErr) {
		return transportErr.Code
	}
	if initial {
		return domain.ErrorSessionBootstrapFailed
	}
	return domain.ErrorSessionRefreshFailed
}

func shouldAttemptRotation(err error) bool {
	var transportErr *ReverseTransportError
	if !errors.As(err, &transportErr) {
		return false
	}
	switch transportErr.Code {
	case domain.ErrorAuthenticationFailed, domain.ErrorUpstreamForbidden, domain.ErrorCredentialExpired:
		return true
	default:
		return false
	}
}
