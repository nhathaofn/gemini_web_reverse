// Package config defines the runtime's configuration surface.
package config

import "time"

const (
	// EngineGeminiWebReverse is the sole inference engine allowed by the
	// runtime architecture.
	EngineGeminiWebReverse = "gemini_web_reverse"
	// ProtocolProfileAuto selects the one immutable reviewed reverse profile.
	// It is intentionally not a name for a runtime-selectable profile registry.
	ProtocolProfileAuto = "auto"
)

// Config is deliberately provider-free. It includes the minimum typed
// configuration surface needed to validate the architecture without loading
// credentials or creating a network client.
type Config struct {
	Runtime         RuntimeConfig         `json:"runtime"`
	Server          ServerConfig          `json:"server,omitempty"`
	Auth            AuthConfig            `json:"auth,omitempty"`
	Reverse         ReverseConfig         `json:"reverse,omitempty"`
	Accounts        []AccountConfig       `json:"accounts,omitempty"`
	Routing         RoutingConfig         `json:"routing,omitempty"`
	Streaming       StreamingConfig       `json:"streaming,omitempty"`
	Uploads         UploadsConfig         `json:"uploads,omitempty"`
	Tools           ToolsConfig           `json:"tools,omitempty"`
	TemporaryClient TemporaryClientConfig `json:"temporary_client,omitempty"`
	Observability   ObservabilityConfig   `json:"observability,omitempty"`
}

type RuntimeConfig struct {
	Engine      string `json:"engine"`
	Environment string `json:"environment,omitempty"`
	InstanceID  string `json:"instance_id,omitempty"`
}

type ServerConfig struct {
	Host         string        `json:"host,omitempty"`
	Port         int           `json:"port,omitempty"`
	ReadTimeout  time.Duration `json:"read_timeout,omitempty"`
	WriteTimeout time.Duration `json:"write_timeout,omitempty"`
	IdleTimeout  time.Duration `json:"idle_timeout,omitempty"`
	MaxBodyBytes int64         `json:"max_body_bytes,omitempty"`
}

type AuthConfig struct {
	InferenceTokenFile           string `json:"inference_token_file,omitempty"`
	AdminTokenFile               string `json:"admin_token_file,omitempty"`
	AllowUnauthenticatedLoopback bool   `json:"allow_unauthenticated_loopback,omitempty"`
}

type ReverseConfig struct {
	ProtocolProfile     string        `json:"protocol_profile,omitempty"`
	BuildLabelOverride  string        `json:"build_label_override,omitempty"`
	BootstrapTimeout    time.Duration `json:"bootstrap_timeout,omitempty"`
	RequestTimeout      time.Duration `json:"request_timeout,omitempty"`
	StreamIdleTimeout   time.Duration `json:"stream_idle_timeout,omitempty"`
	RefreshBeforeExpiry time.Duration `json:"refresh_before_expiry,omitempty"`
	ModelRegistryTTL    time.Duration `json:"model_registry_ttl,omitempty"`
}

type AccountConfig struct {
	ID             string `json:"id"`
	Enabled        bool   `json:"enabled"`
	CredentialFile string `json:"credential_file,omitempty"`
	AuthUser       string `json:"auth_user,omitempty"`
	Proxy          string `json:"proxy,omitempty"`
	MaxConcurrency int    `json:"max_concurrency,omitempty"`
}

type RoutingConfig struct {
	DefaultPolicy                      string `json:"default_policy,omitempty"`
	StrictExactModel                   bool   `json:"strict_exact_model,omitempty"`
	RefreshOnModelMiss                 bool   `json:"refresh_on_model_miss,omitempty"`
	AllowCrossAccountRetryBeforeStream bool   `json:"allow_cross_account_retry_before_stream,omitempty"`
}

type StreamingConfig struct {
	HeartbeatInterval time.Duration `json:"heartbeat_interval,omitempty"`
	FlushEachEvent    bool          `json:"flush_each_event,omitempty"`
}

type UploadsConfig struct {
	MaxFiles       int   `json:"max_files,omitempty"`
	MaxFileBytes   int64 `json:"max_file_bytes,omitempty"`
	MaxTotalBytes  int64 `json:"max_total_bytes,omitempty"`
	AllowRemoteURL bool  `json:"allow_remote_url,omitempty"`
}

type ToolsConfig struct {
	EmulationEnabled            bool `json:"emulation_enabled,omitempty"`
	RequireExplicitRequestOptIn bool `json:"require_explicit_request_opt_in,omitempty"`
	StrictEnvelope              bool `json:"strict_envelope,omitempty"`
	MaxDeclarations             int  `json:"max_declarations,omitempty"`
	MaxDescriptionBytes         int  `json:"max_description_bytes,omitempty"`
	MaxSchemaBytes              int  `json:"max_schema_bytes,omitempty"`
	MaxSchemaDepth              int  `json:"max_schema_depth,omitempty"`
	MaxCalls                    int  `json:"max_calls,omitempty"`
	MaxEnvelopeBytes            int  `json:"max_envelope_bytes,omitempty"`
	MaxArgumentsBytes           int  `json:"max_arguments_bytes,omitempty"`
	MaxArgumentsDepth           int  `json:"max_arguments_depth,omitempty"`
}

// TemporaryClientConfig enables the explicitly local testing handoff. It is
// disabled by default and never changes the canonical inference DTO.
type TemporaryClientConfig struct {
	Enabled    bool   `json:"enabled,omitempty"`
	AccountID  string `json:"account_id,omitempty"`
	TTLSeconds int    `json:"ttl_seconds,omitempty"`
}

type ObservabilityConfig struct {
	LogLevel       string `json:"log_level,omitempty"`
	MetricsEnabled bool   `json:"metrics_enabled,omitempty"`
	TracingEnabled bool   `json:"tracing_enabled,omitempty"`
	LogPayloads    bool   `json:"log_payloads,omitempty"`
}

// Default returns a safe, credential-free configuration. The engine is
// explicitly set rather than inferred from an environment or provider name.
func Default() Config {
	return Config{
		Runtime: RuntimeConfig{
			Engine:      EngineGeminiWebReverse,
			Environment: "development",
		},
		Server: ServerConfig{
			Host:         "127.0.0.1",
			Port:         4982,
			ReadTimeout:  30 * time.Second,
			IdleTimeout:  90 * time.Second,
			MaxBodyBytes: 70 << 20,
		},
		Reverse: ReverseConfig{
			ProtocolProfile:     ProtocolProfileAuto,
			BootstrapTimeout:    30 * time.Second,
			RequestTimeout:      180 * time.Second,
			StreamIdleTimeout:   60 * time.Second,
			RefreshBeforeExpiry: 5 * time.Minute,
			ModelRegistryTTL:    15 * time.Minute,
		},
		Routing: RoutingConfig{
			DefaultPolicy:                      "auto",
			StrictExactModel:                   true,
			RefreshOnModelMiss:                 true,
			AllowCrossAccountRetryBeforeStream: true,
		},
		Streaming: StreamingConfig{
			HeartbeatInterval: 15 * time.Second,
			FlushEachEvent:    true,
		},
		Uploads: UploadsConfig{
			MaxFiles:      10,
			MaxFileBytes:  20 * 1024 * 1024,
			MaxTotalBytes: 50 * 1024 * 1024,
		},
		Tools: ToolsConfig{
			RequireExplicitRequestOptIn: true,
			StrictEnvelope:              true,
			MaxDeclarations:             16,
			MaxDescriptionBytes:         1024,
			MaxSchemaBytes:              32 * 1024,
			MaxSchemaDepth:              16,
			MaxCalls:                    16,
			MaxEnvelopeBytes:            128 * 1024,
			MaxArgumentsBytes:           64 * 1024,
			MaxArgumentsDepth:           16,
		},
		TemporaryClient: TemporaryClientConfig{
			AccountID:  "temp-client",
			TTLSeconds: 1800,
		},
		Observability: ObservabilityConfig{
			LogLevel:       "info",
			MetricsEnabled: true,
		},
	}
}
