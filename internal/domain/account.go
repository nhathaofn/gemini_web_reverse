package domain

// AccountStatus is the redacted operational state of one operator-provisioned
// Gemini Web account. It contains no credential, session, or upstream token.
type AccountStatus string

const (
	AccountInitializing AccountStatus = "initializing"
	AccountReady        AccountStatus = "ready"
	AccountDegraded     AccountStatus = "degraded"
	AccountUnhealthy    AccountStatus = "unhealthy"
	AccountCooldown     AccountStatus = "cooldown"
)

func (s AccountStatus) IsKnown() bool {
	switch s {
	case AccountInitializing, AccountReady, AccountDegraded, AccountUnhealthy, AccountCooldown:
		return true
	default:
		return false
	}
}

// AccountSummary is the canonical, secret-free shape exposed by the internal
// accounts and provider-health routes.
type AccountSummary struct {
	ID             string        `json:"id"`
	Status         AccountStatus `json:"status"`
	ActiveRequests int           `json:"active_requests"`
}

func (s AccountSummary) Validate() error {
	if s.ID == "" {
		return invalidRequest("account.id", "is required")
	}
	if !s.Status.IsKnown() {
		return invalidRequest("account.status", "is unknown")
	}
	if s.ActiveRequests < 0 {
		return invalidRequest("account.active_requests", "must not be negative")
	}
	return nil
}
