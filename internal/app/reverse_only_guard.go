package app

import "gemini-web-runtime/internal/config"

// ReverseOnlyGuard is intentionally small: production has one fixed engine,
// and configuration validation is the only supported way to start it.
type ReverseOnlyGuard struct{}

// Validate rejects any configuration that could select another engine.
func (ReverseOnlyGuard) Validate(cfg config.Config) error {
	return cfg.Validate()
}

// Engine returns the only engine that this runtime can report.
func Engine() string {
	return config.EngineGeminiWebReverse
}
