package geminiweb

import (
	"sync/atomic"
	"time"

	"gemini-web-runtime/internal/domain"
	"gemini-web-runtime/internal/geminiweb/protocol"
)

// SessionSnapshot is immutable private protocol state for one account. Its
// sensitive fields are package-private and its String methods redact them.
type SessionSnapshot struct {
	accountID     string
	xsrfToken     string
	buildLabel    string
	sessionID     string
	pushID        string
	language      string
	models        []domain.ModelRecord
	cookieVersion string
	createdAt     time.Time
	expiresAt     time.Time
}

func (s SessionSnapshot) AccountID() string { return s.accountID }

func (s SessionSnapshot) Models() []domain.ModelRecord {
	return append([]domain.ModelRecord(nil), s.models...)
}

func (s SessionSnapshot) CookieVersion() string { return s.cookieVersion }

func (s SessionSnapshot) CreatedAt() time.Time { return s.createdAt }

func (s SessionSnapshot) ExpiresAt() time.Time { return s.expiresAt }

func (s SessionSnapshot) xsrfTokenValue() string { return s.xsrfToken }

func (s SessionSnapshot) buildLabelValue() string { return s.buildLabel }

func (s SessionSnapshot) sessionIDValue() string { return s.sessionID }

func (s SessionSnapshot) pushIDValue() string { return s.pushID }

func (s SessionSnapshot) languageValue() string { return s.language }

func (SessionSnapshot) String() string { return "SessionSnapshot{redacted}" }

func (SessionSnapshot) GoString() string { return "geminiweb.SessionSnapshot{redacted}" }

func newSessionSnapshot(accountID string, bootstrap protocol.BootstrapData, credential *CredentialSnapshot, now time.Time, ttl time.Duration, buildLabelOverride string) (*SessionSnapshot, error) {
	if err := protocol.ValidateBootstrapData(bootstrap); err != nil {
		return nil, err
	}
	if credential == nil || credential.Version() == "" {
		return nil, &ReverseTransportError{Code: domain.ErrorCredentialExpired}
	}
	if buildLabelOverride != "" {
		// The override is an operator-controlled emergency value. It remains
		// private session state and is never copied into a canonical DTO or log.
		bootstrap.BuildLabel = buildLabelOverride
	}
	models := make([]domain.ModelRecord, 0, len(bootstrap.ModelIDs))
	for _, modelID := range bootstrap.ModelIDs {
		models = append(models, domain.ModelRecord{
			ID:           modelID,
			AccountID:    accountID,
			Capabilities: domain.CapabilitySet{Text: true},
			Entitled:     true,
			Healthy:      true,
			Source:       "bootstrap_html",
			DiscoveredAt: now.UTC(),
		})
	}
	return &SessionSnapshot{
		accountID:     accountID,
		xsrfToken:     bootstrap.XSRFToken,
		buildLabel:    bootstrap.BuildLabel,
		sessionID:     bootstrap.SessionID,
		pushID:        bootstrap.PushID,
		language:      bootstrap.Language,
		models:        models,
		cookieVersion: credential.Version(),
		createdAt:     now.UTC(),
		expiresAt:     now.UTC().Add(ttl),
	}, nil
}

// SessionStore publishes session snapshots atomically so an in-flight reverse
// request can hold the state it started with while refresh commits a newer one.
type SessionStore struct {
	snapshot atomic.Pointer[SessionSnapshot]
}

func (s *SessionStore) Snapshot() (*SessionSnapshot, bool) {
	snapshot := s.snapshot.Load()
	return snapshot, snapshot != nil
}

func (s *SessionStore) Publish(snapshot *SessionSnapshot) {
	s.snapshot.Store(snapshot)
}

func (s *SessionStore) Clear() {
	s.snapshot.Store(nil)
}
