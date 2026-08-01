package accounts

import (
	"context"
	"errors"
	"testing"
	"time"

	"gemini-web-runtime/internal/domain"
)

func TestPoolAutoSelectionIsDeterministicAndLeastLoaded(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	pool := NewPool(func() time.Time { return now })
	for _, id := range []string{"beta", "alpha"} {
		account, err := pool.Add(AccountSpec{ID: id, MaxConcurrency: 2})
		if err != nil {
			t.Fatalf("Add(%q) error = %v", id, err)
		}
		account.MarkReady(now)
	}

	criteria := SelectionCriteria{AccountPolicy: domain.AccountPolicy{Mode: domain.AccountPolicyAuto}, Now: now}
	selected, err := pool.Select(criteria)
	if err != nil {
		t.Fatalf("Select() error = %v", err)
	}
	if got, want := selected.ID(), "alpha"; got != want {
		t.Fatalf("first selected ID = %q, want %q", got, want)
	}
	release, err := selected.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer release()

	selected, err = pool.Select(criteria)
	if err != nil {
		t.Fatalf("Select() with alpha active error = %v", err)
	}
	if got, want := selected.ID(), "beta"; got != want {
		t.Fatalf("least-loaded selected ID = %q, want %q", got, want)
	}
}

func TestPoolEnforcesStickyConversationAndCooldown(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	pool := NewPool(func() time.Time { return now })
	alpha, err := pool.Add(AccountSpec{ID: "alpha"})
	if err != nil {
		t.Fatal(err)
	}
	beta, err := pool.Add(AccountSpec{ID: "beta"})
	if err != nil {
		t.Fatal(err)
	}
	alpha.MarkReady(now)
	beta.MarkReady(now)

	conversation := &domain.ConversationState{AccountID: "beta", ConversationID: "conversation_01"}
	selected, err := pool.Select(SelectionCriteria{
		AccountPolicy: domain.AccountPolicy{Mode: domain.AccountPolicyAuto},
		Conversation:  conversation,
		Now:           now,
	})
	if err != nil {
		t.Fatalf("sticky Select() error = %v", err)
	}
	if got, want := selected.ID(), "beta"; got != want {
		t.Fatalf("sticky selected ID = %q, want %q", got, want)
	}

	beta.MarkCooldown(domain.ErrorUpstreamRateLimited, now)
	_, err = pool.Select(SelectionCriteria{
		AccountPolicy: domain.AccountPolicy{Mode: domain.AccountPolicyAuto},
		Conversation:  conversation,
		Now:           now,
	})
	var selectionErr *SelectionError
	if !errors.As(err, &selectionErr) || selectionErr.Code != domain.ErrorAccountUnavailable {
		t.Fatalf("cooldown sticky selection error = %v, want account_unavailable", err)
	}

	_, err = pool.Select(SelectionCriteria{
		AccountPolicy: domain.AccountPolicy{Mode: domain.AccountPolicyExact, AccountID: "alpha"},
		Conversation:  conversation,
		Now:           now,
	})
	if !errors.As(err, &selectionErr) || selectionErr.Code != domain.ErrorConversationStateInvalid {
		t.Fatalf("mismatched sticky selection error = %v, want conversation_state_invalid", err)
	}
}

func TestPoolReloadAndRemoveAffectOnlyFutureSelections(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	pool := NewPool(func() time.Time { return now })
	old, err := pool.Add(AccountSpec{ID: "primary", MaxConcurrency: 1})
	if err != nil {
		t.Fatal(err)
	}
	old.MarkReady(now)
	if _, err := pool.Reload(AccountSpec{ID: "primary", MaxConcurrency: 2}); err != nil {
		t.Fatalf("Reload() error = %v", err)
	}
	current, found := pool.Get("primary")
	if !found || current == old || current.MaxConcurrency() != 2 {
		t.Fatal("Reload() did not atomically replace future account selection")
	}
	if !pool.Remove("primary") {
		t.Fatal("Remove() = false, want true")
	}
	if _, found := pool.Get("primary"); found {
		t.Fatal("removed account still appears in pool")
	}
}

func TestPoolMaximumCooldownRemainingExposesOnlyAggregateDuration(t *testing.T) {
	now := time.Date(2026, 7, 31, 12, 0, 0, 0, time.UTC)
	pool := NewPool(func() time.Time { return now })
	account, err := pool.Add(AccountSpec{ID: "primary", CooldownPolicy: CooldownPolicy{Initial: 30 * time.Second, Maximum: time.Minute}})
	if err != nil {
		t.Fatal(err)
	}
	account.MarkCooldown(domain.ErrorUpstreamRateLimited, now)
	if got, want := pool.MaximumCooldownRemaining(now), 30*time.Second; got != want {
		t.Fatalf("MaximumCooldownRemaining() = %s, want %s", got, want)
	}
}
