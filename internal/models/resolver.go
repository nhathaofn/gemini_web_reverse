package models

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"gemini-web-runtime/internal/domain"
)

// RegistryRefresher is an internal lifecycle seam, not a provider interface.
// Production wires it to the configured account's Gemini Web session refresh;
// tests use it to prove the required single refresh-on-miss behavior.
type RegistryRefresher interface {
	RefreshModels(ctx context.Context, accountID string) error
}

type RefreshModelsFunc func(context.Context, string) error

func (f RefreshModelsFunc) RefreshModels(ctx context.Context, accountID string) error {
	return f(ctx, accountID)
}

type ResolverConfig struct {
	Registry        *Registry
	Refresher       RegistryRefresher
	CapabilityProbe *CapabilityProbeCoordinator
	// DefaultPolicy is applied only when the canonical request explicitly uses
	// the policy alias "auto". Exact requests and explicit policy aliases retain
	// their requested semantics.
	DefaultPolicy string
}

// Resolver resolves canonical selectors against only account-scoped,
// reverse-discovered models. It has no model map, provider router, or fallback
// model behavior.
type Resolver struct {
	registry        *Registry
	refresher       RegistryRefresher
	capabilityProbe *CapabilityProbeCoordinator
	defaultPolicy   string
}

// ListResolvedModels exposes the current reverse-discovered registry in the
// canonical safe response shape. It has no static catalog, policy alias
// expansion, credential, build label, or private protocol state.
func (r *Resolver) ListResolvedModels() []domain.ResolvedModel {
	if r == nil || r.registry == nil {
		return nil
	}
	records := r.registry.List()
	resolved := make([]domain.ResolvedModel, 0, len(records))
	for _, record := range records {
		resolved = append(resolved, domain.ResolvedModel{
			ID:           record.ID,
			AccountID:    record.AccountID,
			DisplayName:  record.DisplayName,
			Capabilities: record.Capabilities,
		})
	}
	return resolved
}

func NewResolver(config ResolverConfig) (*Resolver, error) {
	if config.Registry == nil {
		return nil, fmt.Errorf("model resolver registry is required")
	}
	defaultPolicy := strings.TrimSpace(config.DefaultPolicy)
	if defaultPolicy == "" {
		defaultPolicy = "auto"
	}
	if err := (domain.ModelSelector{Mode: domain.ModelSelectorPolicy, Value: defaultPolicy}).Validate("default_policy"); err != nil {
		return nil, fmt.Errorf("model resolver default policy is invalid")
	}
	return &Resolver{
		registry:        config.Registry,
		refresher:       config.Refresher,
		capabilityProbe: config.CapabilityProbe,
		defaultPolicy:   defaultPolicy,
	}, nil
}

// Resolution carries both canonical requested selector value and the actual
// reverse-discovered model record chosen for this account.
type Resolution struct {
	RequestedModel string
	Resolved       domain.ResolvedModel
	Requirements   Requirements
}

// ResolutionError contains no credential/session/upstream payload. A caller
// maps Code directly to the canonical RuntimeError taxonomy in Phase 5.
type ResolutionError struct {
	Code domain.ErrorCode
}

func (e *ResolutionError) Error() string {
	return "Gemini Web reverse model resolution failed: " + string(e.Code)
}

// Resolve derives requirements from the canonical request and selects exactly
// one model for the already selected account. Exact misses refresh the registry
// once and then fail; they never select another model.
func (r *Resolver) Resolve(ctx context.Context, accountID string, request domain.GenerateRequest) (Resolution, error) {
	if r == nil || r.registry == nil {
		return Resolution{}, &ResolutionError{Code: domain.ErrorInternal}
	}
	if err := request.Validate(); err != nil {
		return Resolution{}, err
	}
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return Resolution{}, &ResolutionError{Code: domain.ErrorAccountUnavailable}
	}
	selector, requirements, err := r.effectiveSelection(request)
	if err != nil {
		return Resolution{}, err
	}
	return r.resolve(ctx, accountID, request.ModelSelector.Value, selector, requirements)
}

// CanSatisfy is used by the account selector before choosing an auto account.
// It performs no network call; a miss is handled by Resolve's one refresh when
// a concrete account has been selected.
func (r *Resolver) CanSatisfy(accountID string, request domain.GenerateRequest) bool {
	if r == nil || r.registry == nil {
		return false
	}
	if err := request.Validate(); err != nil {
		return false
	}
	selector, requirements, err := r.effectiveSelection(request)
	if err != nil {
		return false
	}
	_, found := r.find(r.registry.Models(strings.TrimSpace(accountID)), selector, requirements)
	return found
}

// ScoreForAccount makes account selection deterministic without allowing HTML
// order to decide anything. It returns zero when the account cannot satisfy
// the request from its current usable registry snapshot.
func (r *Resolver) ScoreForAccount(accountID string, request domain.GenerateRequest) int {
	if r == nil || r.registry == nil {
		return 0
	}
	if err := request.Validate(); err != nil {
		return 0
	}
	selector, requirements, err := r.effectiveSelection(request)
	if err != nil {
		return 0
	}
	record, found := r.find(r.registry.Models(strings.TrimSpace(accountID)), selector, requirements)
	if !found {
		return 0
	}
	return scoreModel(record, selector.Value, requirements)
}

func (r *Resolver) effectiveSelection(request domain.GenerateRequest) (domain.ModelSelector, Requirements, error) {
	selector := request.ModelSelector
	if selector.Mode == domain.ModelSelectorPolicy && selector.Value == "auto" {
		selector.Value = r.defaultPolicy
	}
	effectiveRequest := request
	effectiveRequest.ModelSelector = selector
	requirements, err := RequirementsForRequest(effectiveRequest)
	if err != nil {
		return domain.ModelSelector{}, Requirements{}, err
	}
	return selector, requirements, nil
}

func (r *Resolver) resolve(ctx context.Context, accountID, requestedModel string, selector domain.ModelSelector, requirements Requirements) (Resolution, error) {
	if err := selector.Validate("model"); err != nil {
		return Resolution{}, err
	}
	if record, found := r.find(r.registry.Models(accountID), selector, requirements); found {
		return newResolution(requestedModel, record, requirements), nil
	}
	if r.capabilityProbe != nil {
		if err := r.capabilityProbe.ProbeForSelector(ctx, accountID, selector, requirements); err != nil {
			return Resolution{}, err
		}
		if record, found := r.find(r.registry.Models(accountID), selector, requirements); found {
			return newResolution(requestedModel, record, requirements), nil
		}
	}
	if r.refresher != nil {
		if err := r.refresher.RefreshModels(ctx, accountID); err != nil {
			var resolutionErr *ResolutionError
			if errors.As(err, &resolutionErr) {
				return Resolution{}, resolutionErr
			}
			return Resolution{}, err
		}
		if record, found := r.find(r.registry.Models(accountID), selector, requirements); found {
			return newResolution(requestedModel, record, requirements), nil
		}
		if r.capabilityProbe != nil {
			if err := r.capabilityProbe.ProbeForSelector(ctx, accountID, selector, requirements); err != nil {
				return Resolution{}, err
			}
			if record, found := r.find(r.registry.Models(accountID), selector, requirements); found {
				return newResolution(requestedModel, record, requirements), nil
			}
		}
	}
	return Resolution{}, &ResolutionError{Code: domain.ErrorModelNotAvailable}
}

func (r *Resolver) find(records []domain.ModelRecord, selector domain.ModelSelector, requirements Requirements) (domain.ModelRecord, bool) {
	if selector.Mode == domain.ModelSelectorExact {
		for _, record := range records {
			if record.ID == selector.Value && modelEligible(record, requirements) {
				return record, true
			}
		}
		return domain.ModelRecord{}, false
	}
	record, _, found := findBestModel(records, selector, requirements)
	return record, found
}

func newResolution(requestedModel string, record domain.ModelRecord, requirements Requirements) Resolution {
	return Resolution{
		RequestedModel: requestedModel,
		Resolved: domain.ResolvedModel{
			ID:           record.ID,
			AccountID:    record.AccountID,
			DisplayName:  record.DisplayName,
			Capabilities: record.Capabilities,
		},
		Requirements: requirements,
	}
}
