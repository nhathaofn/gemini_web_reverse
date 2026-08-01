package models

import (
	"testing"
	"time"

	"gemini-web-runtime/internal/domain"
)

func TestRegistryPublishesSortedDeduplicatedAccountSnapshot(t *testing.T) {
	now := time.Date(2026, 7, 31, 12, 0, 0, 0, time.UTC)
	registry, err := NewRegistry(RegistryConfig{TTL: time.Hour, Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	records := []domain.ModelRecord{
		{ID: "gemini-z", AccountID: "primary", Capabilities: domain.CapabilitySet{Text: true}, Entitled: true, Healthy: true, Source: "bootstrap_html", DiscoveredAt: now},
		{ID: "gemini-a-thinking", AccountID: "primary", Capabilities: domain.CapabilitySet{Text: true}, Entitled: true, Healthy: true, Source: "bootstrap_html", DiscoveredAt: now},
		{ID: "gemini-a-thinking", AccountID: "primary", Capabilities: domain.CapabilitySet{Reasoning: true}, Entitled: true, Healthy: true, Source: "capability_probe", DiscoveredAt: now, VerifiedAt: now},
	}
	snapshot, published, err := registry.PublishFromBootstrap("primary", records)
	if err != nil {
		t.Fatalf("PublishFromBootstrap() error = %v", err)
	}
	if !published || snapshot == nil {
		t.Fatal("PublishFromBootstrap() did not publish a snapshot")
	}
	models := snapshot.Models()
	if len(models) != 2 || models[0].ID != "gemini-a-thinking" || models[1].ID != "gemini-z" {
		t.Fatalf("models = %#v, want sorted deduplicated records", models)
	}
	if !models[0].Capabilities.Reasoning || !models[0].Capabilities.Text {
		t.Fatalf("deduplicated capabilities = %#v, want merged facts", models[0].Capabilities)
	}
	models[0].ID = "mutated"
	if got := snapshot.Models()[0].ID; got != "gemini-a-thinking" {
		t.Fatalf("snapshot exposed mutable record slice: %q", got)
	}
}

func TestRegistryRetainsLastKnownGoodWhenDiscoveryIsEmptyAndExpiresForRouting(t *testing.T) {
	now := time.Date(2026, 7, 31, 12, 0, 0, 0, time.UTC)
	registry, err := NewRegistry(RegistryConfig{TTL: time.Minute, Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := registry.Publish("primary", []domain.ModelRecord{{
		ID: "gemini-known", AccountID: "primary", Capabilities: domain.CapabilitySet{Text: true}, Entitled: true, Healthy: true, Source: "bootstrap_html", DiscoveredAt: now,
	}}); err != nil {
		t.Fatal(err)
	}
	previous, published, err := registry.Publish("primary", nil)
	if err != nil || published || previous == nil {
		t.Fatalf("empty discovery = snapshot:%v published:%t err:%v, want retained LKG", previous != nil, published, err)
	}
	if _, found := registry.Snapshot("primary"); !found {
		t.Fatal("fresh LKG snapshot should be usable")
	}
	now = now.Add(time.Minute)
	if _, found := registry.Snapshot("primary"); found {
		t.Fatal("expired LKG snapshot must not be eligible for routing")
	}
	if _, found := registry.LastKnownGood("primary"); !found {
		t.Fatal("expired snapshot must remain available for refresh diagnostics")
	}
}

func TestRegistryRejectsCrossAccountRecord(t *testing.T) {
	registry, err := NewRegistry(RegistryConfig{})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := registry.Publish("primary", []domain.ModelRecord{{
		ID: "gemini-other", AccountID: "other", Source: "bootstrap_html", DiscoveredAt: time.Now(),
	}}); err == nil {
		t.Fatal("Publish() error = nil, want cross-account record rejection")
	}
}
