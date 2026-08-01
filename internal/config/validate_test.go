package config

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func TestValidateRejectsNonReverseEngines(t *testing.T) {
	for _, engine := range []string{"official", "vertex", "openai", "gemini_api"} {
		t.Run(engine, func(t *testing.T) {
			cfg := Default()
			cfg.Runtime.Engine = engine

			err := cfg.Validate()
			var validationErr *ValidationError
			if !errors.As(err, &validationErr) {
				t.Fatalf("Validate() error = %v, want ValidationError", err)
			}
			if validationErr.Code != ErrEngineNotAllowed {
				t.Fatalf("validation code = %q, want %q", validationErr.Code, ErrEngineNotAllowed)
			}
		})
	}
}

func TestDecodeJSONRejectsForbiddenConfigKeys(t *testing.T) {
	for _, key := range ForbiddenConfigKeys() {
		t.Run(key, func(t *testing.T) {
			data, err := json.Marshal(map[string]any{
				"runtime": map[string]any{"engine": EngineGeminiWebReverse},
				"nested":  map[string]any{key: "operator-supplied-value"},
			})
			if err != nil {
				t.Fatalf("Marshal() error = %v", err)
			}

			_, err = DecodeJSON(data)
			var validationErr *ValidationError
			if !errors.As(err, &validationErr) {
				t.Fatalf("DecodeJSON() error = %v, want ValidationError", err)
			}
			if validationErr.Code != ErrForbiddenConfigKey {
				t.Fatalf("validation code = %q, want %q", validationErr.Code, ErrForbiddenConfigKey)
			}
			if validationErr.Key != key {
				t.Fatalf("validation key = %q, want %q", validationErr.Key, key)
			}
		})
	}

	for _, tc := range []struct {
		name string
		json string
		key  string
	}{
		{name: "official API key", json: `{"google_api_key":"not-a-real-secret"}`, key: "google_api_key"},
		{name: "provider selector", json: `{"runtime":{"engine":"gemini_web_reverse"},"provider":"other"}`, key: "provider"},
		{name: "nested forbidden key", json: `{"runtime":{"engine":"gemini_web_reverse"},"nested":{"openai_api_key":"not-a-real-secret"}}`, key: "openai_api_key"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := DecodeJSON([]byte(tc.json))
			var validationErr *ValidationError
			if !errors.As(err, &validationErr) {
				t.Fatalf("DecodeJSON() error = %v, want ValidationError", err)
			}
			if validationErr.Code != ErrForbiddenConfigKey {
				t.Fatalf("validation code = %q, want %q", validationErr.Code, ErrForbiddenConfigKey)
			}
			if validationErr.Key != tc.key {
				t.Fatalf("validation key = %q, want %q", validationErr.Key, tc.key)
			}
		})
	}
}

func TestDecodeJSONAcceptsReverseOnlyConfig(t *testing.T) {
	cfg, err := DecodeJSON([]byte(`{
		"runtime": {
			"engine": "gemini_web_reverse",
			"environment": "test"
		},
		"routing": {
			"default_policy": "auto",
			"strict_exact_model": true
		}
	}`))
	if err != nil {
		t.Fatalf("DecodeJSON() error = %v", err)
	}
	if got, want := cfg.Runtime.Engine, EngineGeminiWebReverse; got != want {
		t.Fatalf("runtime engine = %q, want %q", got, want)
	}
}

func TestDefaultDeclaresEveryReverseRoutingAndStreamingBehavior(t *testing.T) {
	cfg := Default()
	if cfg.Reverse.ProtocolProfile != ProtocolProfileAuto || cfg.Reverse.BootstrapTimeout <= 0 || cfg.Reverse.RequestTimeout <= 0 || cfg.Reverse.StreamIdleTimeout <= 0 || cfg.Reverse.RefreshBeforeExpiry <= 0 || cfg.Reverse.ModelRegistryTTL <= 0 {
		t.Fatalf("reverse defaults = %#v", cfg.Reverse)
	}
	if cfg.Routing.DefaultPolicy != "auto" || !cfg.Routing.StrictExactModel || !cfg.Routing.RefreshOnModelMiss || !cfg.Routing.AllowCrossAccountRetryBeforeStream {
		t.Fatalf("routing defaults = %#v", cfg.Routing)
	}
	if cfg.Streaming.HeartbeatInterval <= 0 || !cfg.Streaming.FlushEachEvent {
		t.Fatalf("streaming defaults = %#v", cfg.Streaming)
	}
}

func TestDecodeJSONRejectsUnknownConfigFields(t *testing.T) {
	_, err := DecodeJSON([]byte(`{"runtime":{"engine":"gemini_web_reverse","unknown":true}}`))
	var validationErr *ValidationError
	if !errors.As(err, &validationErr) {
		t.Fatalf("DecodeJSON() error = %v, want ValidationError", err)
	}
	if validationErr.Code != ErrInvalidConfig {
		t.Fatalf("validation code = %q, want %q", validationErr.Code, ErrInvalidConfig)
	}
}

func TestValidateRejectsUnsafeAccountConfiguration(t *testing.T) {
	for _, account := range []AccountConfig{
		{ID: "", Enabled: true, CredentialFile: "/run/secrets/account.json"},
		{ID: "primary", Enabled: true},
		{ID: "primary", Enabled: true, CredentialFile: "/run/secrets/account.json", MaxConcurrency: -1},
		{ID: "primary", Enabled: true, CredentialFile: "/run/secrets/account.json", AuthUser: "not-a-number"},
		{ID: "primary", Enabled: true, CredentialFile: "/run/secrets/account.json", Proxy: "ftp://proxy.example.test"},
	} {
		cfg := Default()
		cfg.Accounts = []AccountConfig{account}
		err := cfg.Validate()
		var validationErr *ValidationError
		if !errors.As(err, &validationErr) || validationErr.Code != ErrInvalidAccount {
			t.Fatalf("Validate(%+v) error = %v, want %s", account, err, ErrInvalidAccount)
		}
	}

	cfg := Default()
	cfg.Accounts = []AccountConfig{
		{ID: "primary", Enabled: false},
		{ID: "backup", Enabled: true, CredentialFile: "/run/secrets/backup.json", AuthUser: "1"},
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() valid account configuration error = %v", err)
	}
}

func TestValidateRejectsNegativeModelRegistryTTL(t *testing.T) {
	cfg := Default()
	cfg.Reverse.ModelRegistryTTL = -time.Second
	err := cfg.Validate()
	var validationErr *ValidationError
	if !errors.As(err, &validationErr) || validationErr.Code != ErrInvalidConfig || validationErr.Key != "reverse.model_registry_ttl" {
		t.Fatalf("Validate() error = %v, want invalid model registry TTL", err)
	}
}

func TestValidateRejectsNegativeStreamIdleTimeout(t *testing.T) {
	cfg := Default()
	cfg.Reverse.StreamIdleTimeout = -time.Second
	err := cfg.Validate()
	var validationErr *ValidationError
	if !errors.As(err, &validationErr) || validationErr.Code != ErrInvalidConfig || validationErr.Key != "reverse.stream_idle_timeout" {
		t.Fatalf("Validate() error = %v, want invalid stream idle timeout", err)
	}
}

func TestValidateRejectsUnsafeStreamingAndUploadConfiguration(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Config)
		key    string
	}{
		{name: "negative heartbeat", mutate: func(cfg *Config) { cfg.Streaming.HeartbeatInterval = -time.Second }, key: "streaming.heartbeat_interval"},
		{name: "buffered stream events", mutate: func(cfg *Config) { cfg.Streaming.FlushEachEvent = false }, key: "streaming.flush_each_event"},
		{name: "non-auto protocol profile", mutate: func(cfg *Config) { cfg.Reverse.ProtocolProfile = "gemini_web_reverse_v1" }, key: "reverse.protocol_profile"},
		{name: "unsafe build label override", mutate: func(cfg *Config) { cfg.Reverse.BuildLabelOverride = "emergency\nlabel" }, key: "reverse.build_label_override"},
		{name: "unsafe instance identifier", mutate: func(cfg *Config) { cfg.Runtime.InstanceID = "instance with spaces" }, key: "runtime.instance_id"},
		{name: "unknown runtime environment", mutate: func(cfg *Config) { cfg.Runtime.Environment = "staging" }, key: "runtime.environment"},
		{name: "negative bootstrap timeout", mutate: func(cfg *Config) { cfg.Reverse.BootstrapTimeout = -time.Second }, key: "reverse.bootstrap_timeout"},
		{name: "negative request timeout", mutate: func(cfg *Config) { cfg.Reverse.RequestTimeout = -time.Second }, key: "reverse.request_timeout"},
		{name: "negative refresh-before-expiry", mutate: func(cfg *Config) { cfg.Reverse.RefreshBeforeExpiry = -time.Second }, key: "reverse.refresh_before_expiry"},
		{name: "unknown routing policy", mutate: func(cfg *Config) { cfg.Routing.DefaultPolicy = "undocumented" }, key: "routing.default_policy"},
		{name: "exact model fallback", mutate: func(cfg *Config) { cfg.Routing.StrictExactModel = false }, key: "routing.strict_exact_model"},
		{name: "skip model refresh", mutate: func(cfg *Config) { cfg.Routing.RefreshOnModelMiss = false }, key: "routing.refresh_on_model_miss"},
		{name: "zero files", mutate: func(cfg *Config) { cfg.Uploads.MaxFiles = 0 }, key: "uploads.max_files"},
		{name: "zero file bytes", mutate: func(cfg *Config) { cfg.Uploads.MaxFileBytes = 0 }, key: "uploads.max_file_bytes"},
		{name: "small total", mutate: func(cfg *Config) { cfg.Uploads.MaxTotalBytes = cfg.Uploads.MaxFileBytes - 1 }, key: "uploads.max_total_bytes"},
		{name: "remote URL", mutate: func(cfg *Config) { cfg.Uploads.AllowRemoteURL = true }, key: "uploads.allow_remote_url"},
		{name: "tool opt in disabled", mutate: func(cfg *Config) { cfg.Tools.RequireExplicitRequestOptIn = false }, key: "tools.require_explicit_request_opt_in"},
		{name: "tool envelope not strict", mutate: func(cfg *Config) { cfg.Tools.StrictEnvelope = false }, key: "tools.strict_envelope"},
		{name: "zero tool declarations", mutate: func(cfg *Config) { cfg.Tools.MaxDeclarations = 0 }, key: "tools.max_declarations"},
		{name: "zero tool arguments depth", mutate: func(cfg *Config) { cfg.Tools.MaxArgumentsDepth = 0 }, key: "tools.max_arguments_depth"},
		{name: "unknown log level", mutate: func(cfg *Config) { cfg.Observability.LogLevel = "verbose" }, key: "observability.log_level"},
		{name: "payload logging", mutate: func(cfg *Config) { cfg.Observability.LogPayloads = true }, key: "observability.log_payloads"},
		{name: "tracing without reviewed exporter", mutate: func(cfg *Config) { cfg.Observability.TracingEnabled = true }, key: "observability.tracing_enabled"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := Default()
			tc.mutate(&cfg)
			err := cfg.Validate()
			var validationErr *ValidationError
			if !errors.As(err, &validationErr) || validationErr.Code != ErrInvalidConfig || validationErr.Key != tc.key {
				t.Fatalf("Validate() error = %v, want invalid config key %q", err, tc.key)
			}
		})
	}
}

func TestValidateRejectsProductionDebugLogging(t *testing.T) {
	cfg := Default()
	cfg.Runtime.Environment = "production"
	cfg.Observability.LogLevel = "debug"
	err := cfg.Validate()
	var validationErr *ValidationError
	if !errors.As(err, &validationErr) || validationErr.Code != ErrInvalidConfig || validationErr.Key != "observability.log_level" {
		t.Fatalf("Validate() error = %v, want production debug logging rejection", err)
	}
}

func TestValidateAllowsUnauthenticatedModeOnlyForExplicitDevelopmentLoopback(t *testing.T) {
	for _, tc := range []struct {
		name    string
		mutate  func(*Config)
		wantErr bool
	}{
		{
			name: "explicit development IPv4 loopback",
			mutate: func(cfg *Config) {
				cfg.Auth.AllowUnauthenticatedLoopback = true
			},
		},
		{
			name: "production prohibited",
			mutate: func(cfg *Config) {
				cfg.Auth.AllowUnauthenticatedLoopback = true
				cfg.Runtime.Environment = "production"
			},
			wantErr: true,
		},
		{
			name: "wildcard host prohibited",
			mutate: func(cfg *Config) {
				cfg.Auth.AllowUnauthenticatedLoopback = true
				cfg.Server.Host = "0.0.0.0"
			},
			wantErr: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := Default()
			tc.mutate(&cfg)
			err := cfg.Validate()
			if tc.wantErr && err == nil {
				t.Fatal("Validate() unexpectedly succeeded")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("Validate() error = %v", err)
			}
		})
	}
}

func TestValidateTemporaryClientRequiresEnabledConfiguredLoopbackAccount(t *testing.T) {
	cfg := Default()
	cfg.TemporaryClient.Enabled = true
	cfg.Accounts = []AccountConfig{{ID: "temp-client", Enabled: true, CredentialFile: "/run/secrets/temp-placeholder.json"}}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("enabled temporary client configuration rejected: %v", err)
	}

	cfg.Server.Host = "0.0.0.0"
	err := cfg.Validate()
	var validationErr *ValidationError
	if !errors.As(err, &validationErr) || validationErr.Key != "temporary_client.server_host" {
		t.Fatalf("wildcard temporary client validation = %v, want loopback rejection", err)
	}

	cfg = Default()
	cfg.TemporaryClient.Enabled = true
	cfg.Accounts = []AccountConfig{{ID: "primary", Enabled: true, CredentialFile: "/run/secrets/primary.json"}}
	err = cfg.Validate()
	if !errors.As(err, &validationErr) || validationErr.Key != "temporary_client.account_id" {
		t.Fatalf("unregistered temporary account validation = %v", err)
	}
}
