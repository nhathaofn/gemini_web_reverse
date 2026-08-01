package accounts

import (
	"fmt"
	"sort"
	"time"

	"gemini-web-runtime/internal/domain"
)

// CandidateFilter is supplied by the runtime/model layer to exclude an
// otherwise healthy account that cannot satisfy the request's reverse-derived
// model capability. It cannot select another provider.
type CandidateFilter func(*Account) bool

// CandidateScore permits reverse-model routing to favor a known eligible
// account while preserving deterministic least-loaded tie breaking.
type CandidateScore func(*Account) int

type SelectionCriteria struct {
	AccountPolicy domain.AccountPolicy
	Conversation  *domain.ConversationState
	Filter        CandidateFilter
	Score         CandidateScore
	Now           time.Time
}

// SelectionError translates cleanly to a canonical runtime error later. It
// intentionally excludes raw credential or upstream information.
type SelectionError struct {
	Code domain.ErrorCode
}

func (e *SelectionError) Error() string {
	return fmt.Sprintf("reverse account selection failed: %s", e.Code)
}

func (p *Pool) Select(criteria SelectionCriteria) (*Account, error) {
	if err := criteria.AccountPolicy.Validate("account"); err != nil {
		return nil, err
	}
	if criteria.Conversation != nil {
		if err := criteria.Conversation.Validate("conversation"); err != nil {
			return nil, err
		}
	}
	now := criteria.Now
	if now.IsZero() {
		now = p.now()
	}

	if criteria.Conversation != nil {
		if criteria.AccountPolicy.Mode == domain.AccountPolicyExact && criteria.AccountPolicy.AccountID != criteria.Conversation.AccountID {
			return nil, &SelectionError{Code: domain.ErrorConversationStateInvalid}
		}
		return p.selectRequired(criteria.Conversation.AccountID, criteria, now)
	}
	if criteria.AccountPolicy.Mode == domain.AccountPolicyExact {
		return p.selectRequired(criteria.AccountPolicy.AccountID, criteria, now)
	}
	return p.selectAuto(criteria, now)
}

func (p *Pool) selectRequired(accountID string, criteria SelectionCriteria, now time.Time) (*Account, error) {
	account, found := p.Get(accountID)
	if !found || !account.eligible(now) || !matches(criteria.Filter, account) {
		return nil, &SelectionError{Code: domain.ErrorAccountUnavailable}
	}
	if account.ActiveRequests() >= account.MaxConcurrency() {
		return nil, &SelectionError{Code: domain.ErrorAccountOverloaded}
	}
	return account, nil
}

func (p *Pool) selectAuto(criteria SelectionCriteria, now time.Time) (*Account, error) {
	candidates := make([]scoredCandidate, 0)
	healthyAvailable := false
	overloaded := false
	for _, account := range p.snapshotAccounts() {
		if !account.eligible(now) || !matches(criteria.Filter, account) {
			continue
		}
		healthyAvailable = true
		if account.ActiveRequests() >= account.MaxConcurrency() {
			overloaded = true
			continue
		}
		score := 0
		if criteria.Score != nil {
			score = criteria.Score(account)
		}
		candidates = append(candidates, scoredCandidate{
			account: account,
			score:   score,
			active:  account.ActiveRequests(),
		})
	}
	if len(candidates) == 0 {
		if healthyAvailable && overloaded {
			return nil, &SelectionError{Code: domain.ErrorAccountOverloaded}
		}
		return nil, &SelectionError{Code: domain.ErrorAccountUnavailable}
	}
	sort.Slice(candidates, func(left, right int) bool {
		if candidates[left].score != candidates[right].score {
			return candidates[left].score > candidates[right].score
		}
		if candidates[left].active != candidates[right].active {
			return candidates[left].active < candidates[right].active
		}
		return candidates[left].account.ID() < candidates[right].account.ID()
	})
	return candidates[0].account, nil
}

type scoredCandidate struct {
	account *Account
	score   int
	active  int
}

func matches(filter CandidateFilter, account *Account) bool {
	return filter == nil || filter(account)
}
