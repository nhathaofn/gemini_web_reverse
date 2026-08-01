package models

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"gemini-web-runtime/internal/domain"
)

var discoveredModelIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// PublishFromBootstrap accepts only account-scoped records extracted from the
// active Gemini Web session. It is the production discovery entrypoint; no
// static model catalog is consulted.
func (r *Registry) PublishFromBootstrap(accountID string, records []domain.ModelRecord) (*AccountSnapshot, bool, error) {
	return r.Publish(accountID, records)
}

func normalizeDiscoveredModels(accountID string, records []domain.ModelRecord, now time.Time) ([]domain.ModelRecord, error) {
	if len(records) == 0 {
		return nil, nil
	}
	byID := make(map[string]domain.ModelRecord, len(records))
	for _, record := range records {
		normalized, err := normalizeDiscoveredRecord(accountID, record, now)
		if err != nil {
			return nil, err
		}
		current, exists := byID[normalized.ID]
		if !exists {
			byID[normalized.ID] = normalized
			continue
		}
		byID[normalized.ID] = mergeDiscoveredRecords(current, normalized)
	}
	models := make([]domain.ModelRecord, 0, len(byID))
	for _, record := range byID {
		models = append(models, record)
	}
	sort.Slice(models, func(left, right int) bool { return models[left].ID < models[right].ID })
	return models, nil
}

func normalizeDiscoveredRecord(accountID string, record domain.ModelRecord, now time.Time) (domain.ModelRecord, error) {
	record.ID = strings.TrimSpace(record.ID)
	record.AccountID = strings.TrimSpace(record.AccountID)
	record.Source = strings.TrimSpace(record.Source)
	if record.ID == "" || !discoveredModelIDPattern.MatchString(record.ID) {
		return domain.ModelRecord{}, fmt.Errorf("reverse-discovered model ID is invalid")
	}
	if record.AccountID != accountID {
		return domain.ModelRecord{}, fmt.Errorf("reverse-discovered model account does not match registry account")
	}
	if record.Source == "" {
		return domain.ModelRecord{}, fmt.Errorf("reverse-discovered model source is required")
	}
	if record.DiscoveredAt.IsZero() {
		record.DiscoveredAt = now.UTC()
	} else {
		record.DiscoveredAt = record.DiscoveredAt.UTC()
	}
	if !record.VerifiedAt.IsZero() {
		record.VerifiedAt = record.VerifiedAt.UTC()
	}
	// Appearance in an authenticated account's active bootstrap is entitlement
	// evidence. It does not assert every optional capability.
	if record.Source == "bootstrap_html" || record.Source == "bootstrap_structured" {
		record.Entitled = true
		record.Healthy = true
		record.Capabilities = MergeCapabilities(record.Capabilities, InferCapabilitiesFromID(record.ID))
	}
	if err := record.Validate("model"); err != nil {
		return domain.ModelRecord{}, err
	}
	return record, nil
}

func mergeDiscoveredRecords(left, right domain.ModelRecord) domain.ModelRecord {
	preferred, other := left, right
	if discoverySourceRank(right.Source) > discoverySourceRank(left.Source) ||
		(discoverySourceRank(right.Source) == discoverySourceRank(left.Source) && right.VerifiedAt.After(left.VerifiedAt)) {
		preferred, other = right, left
	}
	preferred.Capabilities = MergeCapabilities(left.Capabilities, right.Capabilities)
	if preferred.Source != "capability_probe" {
		preferred.Entitled = left.Entitled || right.Entitled
		preferred.Healthy = left.Healthy || right.Healthy
	}
	if other.DisplayName != "" && preferred.DisplayName == "" {
		preferred.DisplayName = other.DisplayName
	}
	if other.DiscoveredAt.Before(preferred.DiscoveredAt) {
		preferred.DiscoveredAt = other.DiscoveredAt
	}
	if other.VerifiedAt.After(preferred.VerifiedAt) {
		preferred.VerifiedAt = other.VerifiedAt
	}
	return preferred
}

func discoverySourceRank(source string) int {
	switch source {
	case "capability_probe":
		return 3
	case "bootstrap_structured":
		return 2
	case "bootstrap_html":
		return 1
	default:
		return 0
	}
}

// PublishProbeResult applies stronger model-specific evidence to the current
// usable account snapshot. A probe cannot create a model that bootstrap never
// discovered, and it updates the full snapshot so unrelated models remain.
func (r *Registry) PublishProbeResult(accountID, modelID string, result ProbeResult) (domain.ModelRecord, error) {
	snapshot, found := r.Snapshot(accountID)
	if !found {
		return domain.ModelRecord{}, &ResolutionError{Code: domain.ErrorModelNotAvailable}
	}
	modelID = strings.TrimSpace(modelID)
	records := snapshot.Models()
	updated := false
	for index := range records {
		if records[index].ID != modelID {
			continue
		}
		records[index].Capabilities = MergeCapabilities(records[index].Capabilities, result.Capabilities)
		records[index].Entitled = result.Entitled
		records[index].Healthy = result.Healthy
		records[index].Source = "capability_probe"
		if result.VerifiedAt.IsZero() {
			records[index].VerifiedAt = r.now().UTC()
		} else {
			records[index].VerifiedAt = result.VerifiedAt.UTC()
		}
		updated = true
		break
	}
	if !updated {
		return domain.ModelRecord{}, &ResolutionError{Code: domain.ErrorModelNotAvailable}
	}
	if _, _, err := r.Publish(accountID, records); err != nil {
		return domain.ModelRecord{}, err
	}
	for _, record := range r.Models(accountID) {
		if record.ID == modelID {
			return record, nil
		}
	}
	return domain.ModelRecord{}, &ResolutionError{Code: domain.ErrorModelNotAvailable}
}
