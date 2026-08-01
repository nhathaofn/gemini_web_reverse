package models

import (
	"context"
	"errors"
	"testing"
	"time"

	"gemini-web-runtime/internal/accounts"
	"gemini-web-runtime/internal/domain"
)

func TestResolverExactMissRefreshesOnceThenFailsWithoutFallback(t *testing.T) {
	now := time.Date(2026, 7, 31, 12, 0, 0, 0, time.UTC)
	registry := testRegistry(t, now, []domain.ModelRecord{testRecord("primary", "gemini-present", domain.CapabilitySet{Text: true}, now)})
	refreshes := 0
	resolver, err := NewResolver(ResolverConfig{
		Registry: registry,
		Refresher: RefreshModelsFunc(func(context.Context, string) error {
			refreshes++
			return nil
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	request := validGenerateRequest()
	request.ModelSelector = domain.ModelSelector{Mode: domain.ModelSelectorExact, Value: "gemini-missing"}
	_, err = resolver.Resolve(context.Background(), "primary", request)
	var resolutionErr *ResolutionError
	if !errors.As(err, &resolutionErr) || resolutionErr.Code != domain.ErrorModelNotAvailable {
		t.Fatalf("Resolve() error = %v, want model_not_available", err)
	}
	if refreshes != 1 {
		t.Fatalf("refresh calls = %d, want exactly one", refreshes)
	}
}

func TestResolverExactMissCanResolveOnlyTheModelFoundByRefresh(t *testing.T) {
	now := time.Date(2026, 7, 31, 12, 0, 0, 0, time.UTC)
	registry := testRegistry(t, now, []domain.ModelRecord{testRecord("primary", "gemini-present", domain.CapabilitySet{Text: true}, now)})
	resolver, err := NewResolver(ResolverConfig{
		Registry: registry,
		Refresher: RefreshModelsFunc(func(context.Context, string) error {
			_, _, publishErr := registry.Publish("primary", []domain.ModelRecord{
				testRecord("primary", "gemini-exact", domain.CapabilitySet{Text: true}, now),
			})
			return publishErr
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	request := validGenerateRequest()
	request.ModelSelector = domain.ModelSelector{Mode: domain.ModelSelectorExact, Value: "gemini-exact"}
	resolution, err := resolver.Resolve(context.Background(), "primary", request)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if resolution.Resolved.ID != "gemini-exact" || resolution.RequestedModel != "gemini-exact" {
		t.Fatalf("resolution = %#v, want exact reverse-discovered model", resolution)
	}
}

func TestResolverDefaultPolicyChangesOnlyAutoSelectionAndPreservesRequestedModel(t *testing.T) {
	now := time.Date(2026, 7, 31, 12, 0, 0, 0, time.UTC)
	registry := testRegistry(t, now, []domain.ModelRecord{
		testRecord("primary", "gemini-text", domain.CapabilitySet{Text: true}, now),
		testRecord("primary", "gemini-thinking", domain.CapabilitySet{Text: true, Reasoning: true}, now),
	})
	resolver, err := NewResolver(ResolverConfig{Registry: registry, DefaultPolicy: "thinking"})
	if err != nil {
		t.Fatal(err)
	}

	autoRequest := validGenerateRequest()
	autoResolution, err := resolver.Resolve(context.Background(), "primary", autoRequest)
	if err != nil {
		t.Fatalf("Resolve(auto) error = %v", err)
	}
	if autoResolution.RequestedModel != "auto" || autoResolution.Resolved.ID != "gemini-thinking" || !autoResolution.Requirements.Reasoning {
		t.Fatalf("auto resolution = %#v", autoResolution)
	}

	exactRequest := validGenerateRequest()
	exactRequest.ModelSelector = domain.ModelSelector{Mode: domain.ModelSelectorExact, Value: "gemini-text"}
	exactResolution, err := resolver.Resolve(context.Background(), "primary", exactRequest)
	if err != nil {
		t.Fatalf("Resolve(exact) error = %v", err)
	}
	if exactResolution.RequestedModel != "gemini-text" || exactResolution.Resolved.ID != "gemini-text" || exactResolution.Requirements.Reasoning {
		t.Fatalf("exact resolution = %#v", exactResolution)
	}
}

func TestNewResolverRejectsUnknownDefaultPolicy(t *testing.T) {
	now := time.Date(2026, 7, 31, 12, 0, 0, 0, time.UTC)
	registry := testRegistry(t, now, nil)
	if _, err := NewResolver(ResolverConfig{Registry: registry, DefaultPolicy: "unreviewed"}); err == nil {
		t.Fatal("NewResolver() accepted an unknown default policy")
	}
}

func TestListResolvedModelsReturnsOnlyCurrentCanonicalModelFacts(t *testing.T) {
	now := time.Date(2026, 7, 31, 12, 0, 0, 0, time.UTC)
	registry, err := NewRegistry(RegistryConfig{TTL: time.Hour, Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := registry.Publish("primary", []domain.ModelRecord{
		testRecord("primary", "gemini-a", domain.CapabilitySet{Text: true, Reasoning: true}, now),
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := registry.Publish("secondary", []domain.ModelRecord{
		testRecord("secondary", "gemini-z", domain.CapabilitySet{Text: true}, now),
	}); err != nil {
		t.Fatal(err)
	}
	resolver, err := NewResolver(ResolverConfig{Registry: registry})
	if err != nil {
		t.Fatal(err)
	}
	models := resolver.ListResolvedModels()
	if len(models) != 2 || models[0].AccountID != "primary" || models[0].ID != "gemini-a" || models[1].AccountID != "secondary" || models[1].ID != "gemini-z" {
		t.Fatalf("resolved models = %#v", models)
	}
	if models[0].Capabilities.Reasoning != true || models[0].DisplayName != "" {
		t.Fatalf("resolved model fields = %#v", models[0])
	}
}

func TestResolverPolicySelectionDoesNotDependOnBootstrapOrder(t *testing.T) {
	now := time.Date(2026, 7, 31, 12, 0, 0, 0, time.UTC)
	first := []domain.ModelRecord{
		testRecord("primary", "gemini-z", domain.CapabilitySet{Text: true}, now),
		testRecord("primary", "gemini-a", domain.CapabilitySet{Text: true}, now),
	}
	second := []domain.ModelRecord{first[1], first[0]}
	for _, records := range [][]domain.ModelRecord{first, second} {
		registry := testRegistry(t, now, records)
		resolver, err := NewResolver(ResolverConfig{Registry: registry})
		if err != nil {
			t.Fatal(err)
		}
		resolution, err := resolver.Resolve(context.Background(), "primary", validGenerateRequest())
		if err != nil {
			t.Fatal(err)
		}
		if resolution.Resolved.ID != "gemini-a" {
			t.Fatalf("policy resolution = %q, want deterministic gemini-a", resolution.Resolved.ID)
		}
	}
}

func TestResolverRequiresImageAndThinkingCapabilities(t *testing.T) {
	now := time.Date(2026, 7, 31, 12, 0, 0, 0, time.UTC)
	registry := testRegistry(t, now, []domain.ModelRecord{
		testRecord("primary", "gemini-text", domain.CapabilitySet{Text: true}, now),
		testRecord("primary", "gemini-thinking", domain.CapabilitySet{Text: true, Reasoning: true}, now),
		testRecord("primary", "gemini-image", domain.CapabilitySet{Text: true, ImageOutput: true}, now),
	})
	resolver, err := NewResolver(ResolverConfig{Registry: registry})
	if err != nil {
		t.Fatal(err)
	}
	thinking := validGenerateRequest()
	thinking.ModelSelector = domain.ModelSelector{Mode: domain.ModelSelectorPolicy, Value: "thinking"}
	thinkingResolution, err := resolver.Resolve(context.Background(), "primary", thinking)
	if err != nil || thinkingResolution.Resolved.ID != "gemini-thinking" {
		t.Fatalf("thinking resolution = %#v, %v", thinkingResolution, err)
	}
	image := validGenerateRequest()
	image.Options.ImageOutput = true
	imageResolution, err := resolver.Resolve(context.Background(), "primary", image)
	if err != nil || imageResolution.Resolved.ID != "gemini-image" {
		t.Fatalf("image resolution = %#v, %v", imageResolution, err)
	}
}

func TestAccountSelectionExcludesUnhealthyAccountBeforeResolver(t *testing.T) {
	now := time.Date(2026, 7, 31, 12, 0, 0, 0, time.UTC)
	registry := testRegistry(t, now, []domain.ModelRecord{testRecord("healthy", "gemini-model", domain.CapabilitySet{Text: true}, now)})
	if _, _, err := registry.Publish("unhealthy", []domain.ModelRecord{testRecord("unhealthy", "gemini-model", domain.CapabilitySet{Text: true}, now)}); err != nil {
		t.Fatal(err)
	}
	resolver, err := NewResolver(ResolverConfig{Registry: registry})
	if err != nil {
		t.Fatal(err)
	}
	pool := accounts.NewPool(func() time.Time { return now })
	healthy, err := pool.Add(accounts.AccountSpec{ID: "healthy", Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	unhealthy, err := pool.Add(accounts.AccountSpec{ID: "unhealthy", Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	healthy.MarkReady(now)
	unhealthy.MarkUnhealthy(domain.ErrorSessionRefreshFailed, now)
	request := validGenerateRequest()
	account, err := pool.Select(accounts.SelectionCriteria{
		AccountPolicy: request.AccountPolicy,
		Now:           now,
		Filter:        func(candidate *accounts.Account) bool { return resolver.CanSatisfy(candidate.ID(), request) },
		Score:         func(candidate *accounts.Account) int { return resolver.ScoreForAccount(candidate.ID(), request) },
	})
	if err != nil {
		t.Fatal(err)
	}
	if account.ID() != "healthy" {
		t.Fatalf("selected account = %q, want healthy", account.ID())
	}
}

func testRegistry(t *testing.T, now time.Time, records []domain.ModelRecord) *Registry {
	t.Helper()
	registry, err := NewRegistry(RegistryConfig{TTL: time.Hour, Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	if len(records) == 0 {
		return registry
	}
	if _, _, err := registry.Publish(records[0].AccountID, records); err != nil {
		t.Fatal(err)
	}
	return registry
}

func testRecord(accountID, modelID string, capabilities domain.CapabilitySet, now time.Time) domain.ModelRecord {
	return domain.ModelRecord{
		ID:           modelID,
		AccountID:    accountID,
		Capabilities: capabilities,
		Entitled:     true,
		Healthy:      true,
		Source:       "bootstrap_html",
		DiscoveredAt: now,
	}
}
