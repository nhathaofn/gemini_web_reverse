package app

import (
	"errors"
	"testing"

	"gemini-web-runtime/internal/config"
)

func TestReverseOnlyGuardRejectsNonReverseEngine(t *testing.T) {
	cfg := config.Default()
	cfg.Runtime.Engine = "official"

	err := (ReverseOnlyGuard{}).Validate(cfg)
	var validationErr *config.ValidationError
	if !errors.As(err, &validationErr) {
		t.Fatalf("Validate() error = %v, want ValidationError", err)
	}
	if validationErr.Code != config.ErrEngineNotAllowed {
		t.Fatalf("validation code = %q, want %q", validationErr.Code, config.ErrEngineNotAllowed)
	}
}

func TestEngineIsFixed(t *testing.T) {
	if got, want := Engine(), config.EngineGeminiWebReverse; got != want {
		t.Fatalf("Engine() = %q, want %q", got, want)
	}
}
