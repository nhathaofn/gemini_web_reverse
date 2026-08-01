package accounts

import (
	"context"
	"errors"
	"testing"
	"time"

	"gemini-web-runtime/internal/domain"
)

func TestSelectExactDoesNotFallbackAndReportsOverload(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	pool := NewPool(func() time.Time { return now })
	primary, err := pool.Add(AccountSpec{ID: "primary", MaxConcurrency: 1})
	if err != nil {
		t.Fatal(err)
	}
	backup, err := pool.Add(AccountSpec{ID: "backup", MaxConcurrency: 1})
	if err != nil {
		t.Fatal(err)
	}
	primary.MarkReady(now)
	backup.MarkReady(now)

	release, err := primary.Acquire(testContext(t))
	if err != nil {
		t.Fatal(err)
	}
	defer release()

	_, err = pool.Select(SelectionCriteria{
		AccountPolicy: domain.AccountPolicy{Mode: domain.AccountPolicyExact, AccountID: "primary"},
		Now:           now,
	})
	var selectionErr *SelectionError
	if !errors.As(err, &selectionErr) || selectionErr.Code != domain.ErrorAccountOverloaded {
		t.Fatalf("exact selection error = %v, want account_overloaded", err)
	}
}

func TestSelectAutoHonorsFilterAndScore(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	pool := NewPool(func() time.Time { return now })
	for _, id := range []string{"alpha", "beta"} {
		account, err := pool.Add(AccountSpec{ID: id})
		if err != nil {
			t.Fatal(err)
		}
		account.MarkReady(now)
	}
	selected, err := pool.Select(SelectionCriteria{
		AccountPolicy: domain.AccountPolicy{Mode: domain.AccountPolicyAuto},
		Now:           now,
		Filter: func(account *Account) bool {
			return account.ID() != "alpha"
		},
		Score: func(account *Account) int {
			return 10
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := selected.ID(), "beta"; got != want {
		t.Fatalf("selected ID = %q, want %q", got, want)
	}
}

func testContext(t *testing.T) context.Context {
	t.Helper()
	return context.Background()
}
