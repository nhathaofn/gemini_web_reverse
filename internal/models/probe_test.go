package models

import (
	"context"
	"testing"
	"time"

	"gemini-web-runtime/internal/domain"
)

func TestCapabilityProbeSkipsReverseWhenBootstrapMetadataIsEnough(t *testing.T) {
	now := time.Date(2026, 7, 31, 12, 0, 0, 0, time.UTC)
	registry := testRegistry(t, now, []domain.ModelRecord{
		testRecord("primary", "gemini-thinking", domain.CapabilitySet{Text: true, Reasoning: true}, now),
	})
	calls := 0
	probe, err := NewCapabilityProbeCoordinator(CapabilityProbeConfig{
		Registry: registry,
		Prober: CapabilityProbeFunc(func(context.Context, string, string, Requirements) (ProbeResult, error) {
			calls++
			return ProbeResult{}, nil
		}),
		Now: func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	err = probe.ProbeForSelector(context.Background(), "primary", domain.ModelSelector{Mode: domain.ModelSelectorPolicy, Value: "thinking"}, Requirements{Text: true, Reasoning: true})
	if err != nil {
		t.Fatalf("ProbeForSelector() error = %v", err)
	}
	if calls != 0 {
		t.Fatalf("reverse probe calls = %d, want 0 when bootstrap is sufficient", calls)
	}
}

func TestCapabilityProbeCachesAndRateLimitsUnsupportedCapability(t *testing.T) {
	now := time.Date(2026, 7, 31, 12, 0, 0, 0, time.UTC)
	registry := testRegistry(t, now, []domain.ModelRecord{
		testRecord("primary", "gemini-text", domain.CapabilitySet{Text: true}, now),
	})
	calls := 0
	probe, err := NewCapabilityProbeCoordinator(CapabilityProbeConfig{
		Registry:        registry,
		MinimumInterval: time.Minute,
		CacheTTL:        time.Second,
		Now:             func() time.Time { return now },
		Prober: CapabilityProbeFunc(func(context.Context, string, string, Requirements) (ProbeResult, error) {
			calls++
			return ProbeResult{Capabilities: domain.CapabilitySet{Text: true}, Entitled: true, Healthy: true}, nil
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	selector := domain.ModelSelector{Mode: domain.ModelSelectorExact, Value: "gemini-text"}
	requirements := Requirements{Text: true, ImageOutput: true}
	if err := probe.ProbeForSelector(context.Background(), "primary", selector, requirements); err != nil {
		t.Fatal(err)
	}
	if err := probe.ProbeForSelector(context.Background(), "primary", selector, requirements); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("calls after cached probe = %d, want 1", calls)
	}
	now = now.Add(2 * time.Second)
	if err := probe.ProbeForSelector(context.Background(), "primary", selector, requirements); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("calls inside minimum interval = %d, want 1", calls)
	}
	now = now.Add(time.Minute)
	if err := probe.ProbeForSelector(context.Background(), "primary", selector, requirements); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("calls after minimum interval = %d, want 2", calls)
	}
	records := registry.Models("primary")
	if len(records) != 1 || records[0].Source != "capability_probe" || records[0].VerifiedAt.IsZero() {
		t.Fatalf("probe result was not cached in registry: %#v", records)
	}
}
