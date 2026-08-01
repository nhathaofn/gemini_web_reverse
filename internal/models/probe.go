package models

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"gemini-web-runtime/internal/domain"
)

const (
	defaultProbeMinimumInterval = time.Minute
	defaultProbeCacheTTL        = 15 * time.Minute
)

// ProbeResult contains only model capability/availability facts. It has no
// raw response, cookie, XSRF, session, build label, or upstream body.
type ProbeResult struct {
	Capabilities domain.CapabilitySet
	Entitled     bool
	Healthy      bool
	VerifiedAt   time.Time
}

// CapabilityProber has one production implementation: Gemini Web reverse
// protocol probing. The narrow interface is a transport/test seam, not a
// provider abstraction or a model source.
type CapabilityProber interface {
	ProbeCapabilities(ctx context.Context, accountID, modelID string, requirements Requirements) (ProbeResult, error)
}

type CapabilityProbeFunc func(context.Context, string, string, Requirements) (ProbeResult, error)

func (f CapabilityProbeFunc) ProbeCapabilities(ctx context.Context, accountID, modelID string, requirements Requirements) (ProbeResult, error) {
	return f(ctx, accountID, modelID, requirements)
}

type CapabilityProbeConfig struct {
	Registry        *Registry
	Prober          CapabilityProber
	MinimumInterval time.Duration
	CacheTTL        time.Duration
	Now             func() time.Time
}

type probeKey struct {
	accountID string
	modelID   string
}

type probeCacheEntry struct {
	result    ProbeResult
	expiresAt time.Time
}

type probeCall struct {
	done   chan struct{}
	record domain.ModelRecord
	err    error
}

// CapabilityProbeCoordinator rate-limits and coalesces account/model probes.
// The registry is the durable in-memory cache of resulting model facts; the
// private cache additionally prevents repeated unsupported probes.
type CapabilityProbeCoordinator struct {
	registry        *Registry
	prober          CapabilityProber
	minimumInterval time.Duration
	cacheTTL        time.Duration
	now             func() time.Time

	mu       sync.Mutex
	cache    map[probeKey]probeCacheEntry
	attempts map[probeKey]time.Time
	inflight map[probeKey]*probeCall
}

func NewCapabilityProbeCoordinator(config CapabilityProbeConfig) (*CapabilityProbeCoordinator, error) {
	if config.Registry == nil {
		return nil, fmt.Errorf("capability probe registry is required")
	}
	if config.Prober == nil {
		return nil, fmt.Errorf("Gemini Web capability prober is required")
	}
	minimumInterval := config.MinimumInterval
	if minimumInterval == 0 {
		minimumInterval = defaultProbeMinimumInterval
	}
	if minimumInterval <= 0 {
		return nil, fmt.Errorf("capability probe minimum interval must be positive")
	}
	cacheTTL := config.CacheTTL
	if cacheTTL == 0 {
		cacheTTL = defaultProbeCacheTTL
	}
	if cacheTTL <= 0 {
		return nil, fmt.Errorf("capability probe cache TTL must be positive")
	}
	now := config.Now
	if now == nil {
		now = time.Now
	}
	return &CapabilityProbeCoordinator{
		registry:        config.Registry,
		prober:          config.Prober,
		minimumInterval: minimumInterval,
		cacheTTL:        cacheTTL,
		now:             now,
		cache:           make(map[probeKey]probeCacheEntry),
		attempts:        make(map[probeKey]time.Time),
		inflight:        make(map[probeKey]*probeCall),
	}, nil
}

// ProbeForSelector makes no network request when current bootstrap/probe
// metadata already satisfies the request. On a miss, it probes only models
// actually discovered for that account, in deterministic ID order.
func (p *CapabilityProbeCoordinator) ProbeForSelector(ctx context.Context, accountID string, selector domain.ModelSelector, requirements Requirements) error {
	if p == nil {
		return nil
	}
	accountID = strings.TrimSpace(accountID)
	records := p.registry.Models(accountID)
	if len(records) == 0 {
		return nil
	}
	sort.Slice(records, func(left, right int) bool { return records[left].ID < records[right].ID })
	for _, record := range records {
		if selector.Mode == domain.ModelSelectorExact && record.ID != selector.Value {
			continue
		}
		if !record.Entitled || !record.Healthy {
			continue
		}
		if requirements.SatisfiedBy(record.Capabilities) {
			return nil
		}
		if _, err := p.probeRecord(ctx, record, requirements); err != nil {
			return err
		}
		if refreshed := p.registry.Models(accountID); selectorHasEligibleModel(refreshed, selector, requirements) {
			return nil
		}
	}
	return nil
}

func (p *CapabilityProbeCoordinator) probeRecord(ctx context.Context, record domain.ModelRecord, requirements Requirements) (domain.ModelRecord, error) {
	key := probeKey{accountID: record.AccountID, modelID: record.ID}
	now := p.now().UTC()
	p.mu.Lock()
	if cached, found := p.cache[key]; found && now.Before(cached.expiresAt) {
		p.mu.Unlock()
		return p.currentRecord(record.AccountID, record.ID)
	}
	if call, found := p.inflight[key]; found {
		p.mu.Unlock()
		select {
		case <-ctx.Done():
			return domain.ModelRecord{}, ctx.Err()
		case <-call.done:
			return call.record, call.err
		}
	}
	if attemptedAt, found := p.attempts[key]; found && now.Sub(attemptedAt) < p.minimumInterval {
		p.mu.Unlock()
		return p.currentRecord(record.AccountID, record.ID)
	}
	call := &probeCall{done: make(chan struct{})}
	p.inflight[key] = call
	p.attempts[key] = now
	p.mu.Unlock()

	result, err := p.prober.ProbeCapabilities(ctx, record.AccountID, record.ID, requirements)
	if err == nil {
		if result.VerifiedAt.IsZero() {
			result.VerifiedAt = now
		}
		call.record, err = p.registry.PublishProbeResult(record.AccountID, record.ID, result)
		if err == nil {
			p.mu.Lock()
			p.cache[key] = probeCacheEntry{result: result, expiresAt: now.Add(p.cacheTTL)}
			p.mu.Unlock()
		}
	}
	call.err = err
	p.mu.Lock()
	delete(p.inflight, key)
	close(call.done)
	p.mu.Unlock()
	return call.record, call.err
}

func (p *CapabilityProbeCoordinator) currentRecord(accountID, modelID string) (domain.ModelRecord, error) {
	for _, record := range p.registry.Models(accountID) {
		if record.ID == modelID {
			return record, nil
		}
	}
	return domain.ModelRecord{}, &ResolutionError{Code: domain.ErrorModelNotAvailable}
}

func selectorHasEligibleModel(records []domain.ModelRecord, selector domain.ModelSelector, requirements Requirements) bool {
	if selector.Mode == domain.ModelSelectorExact {
		for _, record := range records {
			if record.ID == selector.Value && modelEligible(record, requirements) {
				return true
			}
		}
		return false
	}
	_, _, found := findBestModel(records, selector, requirements)
	return found
}
