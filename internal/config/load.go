package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
)

// LoadFile loads a JSON configuration file. Credentials are intentionally not
// loaded by this Phase 0 configuration layer.
func LoadFile(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read runtime configuration: %w", err)
	}
	return DecodeJSON(data)
}

// DecodeJSON validates raw configuration keys, decodes only known fields, and
// applies the reverse-only configuration guard.
func DecodeJSON(data []byte) (Config, error) {
	if err := validateRawConfig(data); err != nil {
		return Config{}, err
	}

	cfg := Default()
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&cfg); err != nil {
		return Config{}, &ValidationError{Code: ErrInvalidConfig, Err: err}
	}
	if _, err := ensureEndOfJSON(decoder); err != nil {
		return Config{}, &ValidationError{Code: ErrInvalidConfig, Err: err}
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Decode reads JSON from an arbitrary source, which is useful for tests and
// for a future configuration source that remains credential-safe.
func Decode(reader io.Reader) (Config, error) {
	data, err := io.ReadAll(reader)
	if err != nil {
		return Config{}, fmt.Errorf("read runtime configuration: %w", err)
	}
	return DecodeJSON(data)
}
