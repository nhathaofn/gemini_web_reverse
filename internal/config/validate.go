package config

import (
	"fmt"
	"net"
	"net/url"
	"strings"
)

// Validate enforces the architecture-level configuration invariants.
func (c Config) Validate() error {
	if c.Runtime.Engine != EngineGeminiWebReverse {
		return &ValidationError{
			Code: ErrEngineNotAllowed,
			Err:  fmt.Errorf("runtime.engine must be %q", EngineGeminiWebReverse),
		}
	}
	if !validRuntimeEnvironment(c.Runtime.Environment) {
		return &ValidationError{Code: ErrInvalidConfig, Key: "runtime.environment"}
	}
	if !validInstanceID(c.Runtime.InstanceID) {
		return &ValidationError{Code: ErrInvalidConfig, Key: "runtime.instance_id"}
	}
	if c.Reverse.BootstrapTimeout < 0 {
		return &ValidationError{Code: ErrInvalidConfig, Key: "reverse.bootstrap_timeout"}
	}
	if c.Reverse.RequestTimeout < 0 {
		return &ValidationError{Code: ErrInvalidConfig, Key: "reverse.request_timeout"}
	}
	if c.Reverse.RefreshBeforeExpiry < 0 {
		return &ValidationError{Code: ErrInvalidConfig, Key: "reverse.refresh_before_expiry"}
	}
	if c.Reverse.ModelRegistryTTL < 0 {
		return &ValidationError{Code: ErrInvalidConfig, Key: "reverse.model_registry_ttl"}
	}
	if c.Reverse.StreamIdleTimeout < 0 {
		return &ValidationError{Code: ErrInvalidConfig, Key: "reverse.stream_idle_timeout"}
	}
	// Production has one immutable reviewed profile. "auto" means that fixed
	// profile; accepting a private profile name here would turn configuration
	// into an unreviewed profile selector.
	if c.Reverse.ProtocolProfile != ProtocolProfileAuto {
		return &ValidationError{Code: ErrInvalidConfig, Key: "reverse.protocol_profile"}
	}
	if !validBuildLabelOverride(c.Reverse.BuildLabelOverride) {
		return &ValidationError{Code: ErrInvalidConfig, Key: "reverse.build_label_override"}
	}
	if !isKnownRoutingPolicy(c.Routing.DefaultPolicy) {
		return &ValidationError{Code: ErrInvalidConfig, Key: "routing.default_policy"}
	}
	// These switches express non-negotiable canonical invariants. Rejecting a
	// weakening value at startup is an active fail-closed behavior, not a
	// no-op configuration knob.
	if !c.Routing.StrictExactModel {
		return &ValidationError{Code: ErrInvalidConfig, Key: "routing.strict_exact_model"}
	}
	if !c.Routing.RefreshOnModelMiss {
		return &ValidationError{Code: ErrInvalidConfig, Key: "routing.refresh_on_model_miss"}
	}
	if strings.TrimSpace(c.Server.Host) == "" {
		return &ValidationError{Code: ErrInvalidConfig, Key: "server.host"}
	}
	if c.Server.Port <= 0 || c.Server.Port > 65535 {
		return &ValidationError{Code: ErrInvalidConfig, Key: "server.port"}
	}
	if c.Server.ReadTimeout <= 0 {
		return &ValidationError{Code: ErrInvalidConfig, Key: "server.read_timeout"}
	}
	if c.Server.WriteTimeout < 0 {
		return &ValidationError{Code: ErrInvalidConfig, Key: "server.write_timeout"}
	}
	if c.Server.IdleTimeout <= 0 {
		return &ValidationError{Code: ErrInvalidConfig, Key: "server.idle_timeout"}
	}
	if c.Server.MaxBodyBytes <= 0 {
		return &ValidationError{Code: ErrInvalidConfig, Key: "server.max_body_bytes"}
	}
	if c.Auth.AllowUnauthenticatedLoopback && (c.Runtime.Environment != "development" || !isLoopbackServerHost(c.Server.Host)) {
		return &ValidationError{Code: ErrInvalidConfig, Key: "auth.allow_unauthenticated_loopback"}
	}
	if c.TemporaryClient.Enabled {
		if !isLoopbackServerHost(c.Server.Host) {
			return &ValidationError{Code: ErrInvalidConfig, Key: "temporary_client.server_host"}
		}
		if strings.TrimSpace(c.TemporaryClient.AccountID) == "" {
			return &ValidationError{Code: ErrInvalidConfig, Key: "temporary_client.account_id"}
		}
		if c.TemporaryClient.TTLSeconds <= 0 {
			return &ValidationError{Code: ErrInvalidConfig, Key: "temporary_client.ttl_seconds"}
		}
	}
	if c.Streaming.HeartbeatInterval < 0 {
		return &ValidationError{Code: ErrInvalidConfig, Key: "streaming.heartbeat_interval"}
	}
	// The canonical streaming contract requires every event to be flushed as it
	// is derived from upstream bytes. Buffered delivery is not a supported mode.
	if !c.Streaming.FlushEachEvent {
		return &ValidationError{Code: ErrInvalidConfig, Key: "streaming.flush_each_event"}
	}
	if c.Uploads.MaxFiles <= 0 {
		return &ValidationError{Code: ErrInvalidConfig, Key: "uploads.max_files"}
	}
	if c.Uploads.MaxFileBytes <= 0 {
		return &ValidationError{Code: ErrInvalidConfig, Key: "uploads.max_file_bytes"}
	}
	if c.Uploads.MaxTotalBytes <= 0 || c.Uploads.MaxTotalBytes < c.Uploads.MaxFileBytes {
		return &ValidationError{Code: ErrInvalidConfig, Key: "uploads.max_total_bytes"}
	}
	// The canonical contract deliberately has no remote-URL part. Rejecting a
	// future-looking flag is safer than silently enabling an arbitrary fetch
	// path before its contract and SSRF policy are explicitly designed.
	if c.Uploads.AllowRemoteURL {
		return &ValidationError{Code: ErrInvalidConfig, Key: "uploads.allow_remote_url"}
	}
	if !c.Tools.RequireExplicitRequestOptIn {
		return &ValidationError{Code: ErrInvalidConfig, Key: "tools.require_explicit_request_opt_in"}
	}
	if !c.Tools.StrictEnvelope {
		return &ValidationError{Code: ErrInvalidConfig, Key: "tools.strict_envelope"}
	}
	if c.Tools.MaxDeclarations <= 0 {
		return &ValidationError{Code: ErrInvalidConfig, Key: "tools.max_declarations"}
	}
	if c.Tools.MaxDescriptionBytes <= 0 {
		return &ValidationError{Code: ErrInvalidConfig, Key: "tools.max_description_bytes"}
	}
	if c.Tools.MaxSchemaBytes <= 0 {
		return &ValidationError{Code: ErrInvalidConfig, Key: "tools.max_schema_bytes"}
	}
	if c.Tools.MaxSchemaDepth <= 0 {
		return &ValidationError{Code: ErrInvalidConfig, Key: "tools.max_schema_depth"}
	}
	if c.Tools.MaxCalls <= 0 {
		return &ValidationError{Code: ErrInvalidConfig, Key: "tools.max_calls"}
	}
	if c.Tools.MaxEnvelopeBytes <= 0 {
		return &ValidationError{Code: ErrInvalidConfig, Key: "tools.max_envelope_bytes"}
	}
	if c.Tools.MaxArgumentsBytes <= 0 {
		return &ValidationError{Code: ErrInvalidConfig, Key: "tools.max_arguments_bytes"}
	}
	if c.Tools.MaxArgumentsDepth <= 0 {
		return &ValidationError{Code: ErrInvalidConfig, Key: "tools.max_arguments_depth"}
	}
	logLevel := strings.ToLower(strings.TrimSpace(c.Observability.LogLevel))
	if logLevel != "" && logLevel != "debug" && logLevel != "info" && logLevel != "warn" && logLevel != "error" {
		return &ValidationError{Code: ErrInvalidConfig, Key: "observability.log_level"}
	}
	if logLevel == "debug" && c.Runtime.Environment != "development" {
		return &ValidationError{Code: ErrInvalidConfig, Key: "observability.log_level"}
	}
	// Payloads are never a supported debug surface: prompts, canonical bodies,
	// and raw reverse records are forbidden in logs in every environment.
	if c.Observability.LogPayloads {
		return &ValidationError{Code: ErrInvalidConfig, Key: "observability.log_payloads"}
	}
	// No trace exporter is implemented in this reverse runtime. Failing closed
	// avoids a configuration that could silently serialize a credential or
	// private session snapshot through an unreviewed trace integration.
	if c.Observability.TracingEnabled {
		return &ValidationError{Code: ErrInvalidConfig, Key: "observability.tracing_enabled"}
	}
	seenAccountIDs := make(map[string]struct{}, len(c.Accounts))
	for _, account := range c.Accounts {
		id := strings.TrimSpace(account.ID)
		if id == "" {
			return &ValidationError{Code: ErrInvalidAccount, Key: "accounts.id"}
		}
		if _, exists := seenAccountIDs[id]; exists {
			return &ValidationError{Code: ErrInvalidAccount, Key: "accounts.id"}
		}
		seenAccountIDs[id] = struct{}{}
		if account.Enabled && strings.TrimSpace(account.CredentialFile) == "" {
			return &ValidationError{Code: ErrInvalidAccount, Key: "accounts.credential_file"}
		}
		if account.MaxConcurrency < 0 {
			return &ValidationError{Code: ErrInvalidAccount, Key: "accounts.max_concurrency"}
		}
		for _, character := range strings.TrimSpace(account.AuthUser) {
			if character < '0' || character > '9' {
				return &ValidationError{Code: ErrInvalidAccount, Key: "accounts.auth_user"}
			}
		}
		if proxy := strings.TrimSpace(account.Proxy); proxy != "" {
			parsed, err := url.Parse(proxy)
			if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Fragment != "" {
				return &ValidationError{Code: ErrInvalidAccount, Key: "accounts.proxy"}
			}
		}
	}
	if c.TemporaryClient.Enabled {
		found := false
		for _, account := range c.Accounts {
			if account.Enabled && strings.TrimSpace(account.ID) == strings.TrimSpace(c.TemporaryClient.AccountID) {
				found = true
				break
			}
		}
		if !found {
			return &ValidationError{Code: ErrInvalidAccount, Key: "temporary_client.account_id"}
		}
	}
	return nil
}

func isLoopbackServerHost(host string) bool {
	parsed := net.ParseIP(strings.TrimSpace(host))
	return parsed != nil && parsed.IsLoopback()
}

func isKnownRoutingPolicy(value string) bool {
	switch strings.TrimSpace(value) {
	case "auto", "fast", "balanced", "thinking", "image", "research":
		return true
	default:
		return false
	}
}

func validBuildLabelOverride(value string) bool {
	if value == "" {
		return true
	}
	if strings.TrimSpace(value) != value || len(value) > 256 {
		return false
	}
	for _, character := range value {
		if character < 0x20 || character == 0x7f {
			return false
		}
	}
	return true
}

func validInstanceID(value string) bool {
	if value == "" {
		return true
	}
	if strings.TrimSpace(value) != value || len(value) > 128 {
		return false
	}
	for _, character := range value {
		if (character >= 'a' && character <= 'z') ||
			(character >= 'A' && character <= 'Z') ||
			(character >= '0' && character <= '9') ||
			character == '-' || character == '_' || character == '.' ||
			character == ':' || character == '/' || character == '@' {
			continue
		}
		return false
	}
	return true
}

func validRuntimeEnvironment(value string) bool {
	switch strings.TrimSpace(value) {
	case "development", "production", "test":
		return true
	default:
		return false
	}
}
