package models

import (
	"sort"

	"gemini-web-runtime/internal/domain"
)

type scoredModel struct {
	record domain.ModelRecord
	score  int
}

func findBestModel(records []domain.ModelRecord, selector domain.ModelSelector, requirements Requirements) (domain.ModelRecord, int, bool) {
	candidates := make([]scoredModel, 0, len(records))
	for _, record := range records {
		if !modelEligible(record, requirements) {
			continue
		}
		candidates = append(candidates, scoredModel{
			record: record,
			score:  scoreModel(record, selector.Value, requirements),
		})
	}
	if len(candidates) == 0 {
		return domain.ModelRecord{}, 0, false
	}
	sort.Slice(candidates, func(left, right int) bool {
		if candidates[left].score != candidates[right].score {
			return candidates[left].score > candidates[right].score
		}
		// Model IDs, not bootstrap encounter order, are the deterministic tie
		// breaker. They are reverse-discovered facts rather than a default list.
		return candidates[left].record.ID < candidates[right].record.ID
	})
	return candidates[0].record, candidates[0].score, true
}

func modelEligible(record domain.ModelRecord, requirements Requirements) bool {
	return record.Entitled && record.Healthy && requirements.SatisfiedBy(record.Capabilities)
}

func scoreModel(record domain.ModelRecord, policy string, requirements Requirements) int {
	score := capabilityScore(record.Capabilities)
	if !record.VerifiedAt.IsZero() {
		score += 100
	}
	score += discoverySourceRank(record.Source) * 10
	// Policy aliases add value only for capabilities established by the
	// account-scoped record. They never map to an undeclared model ID.
	switch policy {
	case "thinking":
		if record.Capabilities.Reasoning {
			score += 50
		}
	case "image":
		if record.Capabilities.ImageOutput {
			score += 50
		}
	case "research":
		if record.Capabilities.Research {
			score += 50
		}
	case "fast", "balanced", "auto":
		// No unverified model-name ranking is introduced for these aliases.
	}
	if requirements.ImageInput && record.Capabilities.ImageInput {
		score += 5
	}
	if requirements.ImageOutput && record.Capabilities.ImageOutput {
		score += 5
	}
	if requirements.Reasoning && record.Capabilities.Reasoning {
		score += 5
	}
	if requirements.Research && record.Capabilities.Research {
		score += 5
	}
	return score
}

func capabilityScore(capabilities domain.CapabilitySet) int {
	score := 0
	if capabilities.Text {
		score++
	}
	if capabilities.ImageInput {
		score++
	}
	if capabilities.ImageOutput {
		score++
	}
	if capabilities.Reasoning {
		score++
	}
	if capabilities.Research {
		score++
	}
	if capabilities.ToolEmulation {
		score++
	}
	return score
}
