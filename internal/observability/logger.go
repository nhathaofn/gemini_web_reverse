package observability

import (
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"gemini-web-runtime/internal/domain"
)

// LogLevel controls filtering of the fixed safe event shapes below. No level
// permits request/response bodies, prompts, credentials, or raw upstream data.
type LogLevel string

const (
	LogLevelDebug LogLevel = "debug"
	LogLevelInfo  LogLevel = "info"
	LogLevelWarn  LogLevel = "warn"
	LogLevelError LogLevel = "error"
)

// LoggerConfig has a standard-library sink solely to preserve the existing
// composition root API. Logger owns the JSON event shape; callers cannot pass
// arbitrary maps or errors that could contain a secret.
type LoggerConfig struct {
	Sink        *log.Logger
	Level       string
	Environment string
	// InstanceID is an optional operator-supplied, safe operational label. It
	// is attached to fixed log records only; it cannot introduce arbitrary log
	// fields or payload content.
	InstanceID string
	Now        func() time.Time
}

type Logger struct {
	sink       *log.Logger
	level      LogLevel
	instanceID string
	now        func() time.Time
}

func NewLogger(config LoggerConfig) (*Logger, error) {
	level, err := ParseLogLevel(config.Level)
	if err != nil {
		return nil, err
	}
	if level == LogLevelDebug && strings.TrimSpace(config.Environment) != "development" {
		return nil, fmt.Errorf("debug runtime logging requires development environment")
	}
	sink := config.Sink
	if sink == nil {
		sink = log.Default()
	}
	// A caller may pass log.Default(), which prepends timestamps and would make
	// the structured payload no longer valid JSON. Preserve only its writer and
	// let this package own the complete safe record shape.
	sink = log.New(sink.Writer(), "", 0)
	now := config.Now
	if now == nil {
		now = time.Now
	}
	return &Logger{sink: sink, level: level, instanceID: safeIdentifier(config.InstanceID), now: now}, nil
}

func ParseLogLevel(value string) (LogLevel, error) {
	switch LogLevel(strings.ToLower(strings.TrimSpace(value))) {
	case "", LogLevelInfo:
		return LogLevelInfo, nil
	case LogLevelDebug, LogLevelWarn, LogLevelError:
		return LogLevel(strings.ToLower(strings.TrimSpace(value))), nil
	default:
		return "", fmt.Errorf("runtime log level is invalid")
	}
}

type RequestOutcome string

const (
	RequestOutcomeSuccess RequestOutcome = "success"
	RequestOutcomeFailure RequestOutcome = "failure"
)

// RequestLog is intentionally limited to the mandatory safe operational
// fields. In particular it has no prompt, body, header, response text, raw
// upstream error, cookie, credential, session token, or tool argument field.
type RequestLog struct {
	RequestID        string
	AccountID        string
	RequestedModel   string
	ResolvedModel    string
	ProtocolProfile  string
	Stream           bool
	Outcome          RequestOutcome
	Latency          time.Duration
	UpstreamAttempts int
	ErrorCode        domain.ErrorCode
}

// HTTPLog describes transport completion without recording a URL query,
// header, request body, or response body. Route must be a fixed route label,
// never an arbitrary raw path.
type HTTPLog struct {
	RequestID  string
	Method     string
	Route      string
	StatusCode int
	Latency    time.Duration
}

type LifecycleEvent string

const (
	LifecycleRuntimeInitialized        LifecycleEvent = "runtime.initialized"
	LifecycleStartupBlocked            LifecycleEvent = "runtime.startup_blocked"
	LifecycleStoppedWithError          LifecycleEvent = "runtime.stopped_with_error"
	LifecycleCredentialUnavailable     LifecycleEvent = "reverse.credential_unavailable"
	LifecycleSessionUnavailable        LifecycleEvent = "reverse.session_unavailable"
	LifecycleModelDiscoveryUnavailable LifecycleEvent = "reverse.model_discovery_unavailable"
	LifecycleBuildLabelOverrideActive  LifecycleEvent = "reverse.build_label_override_active"
)

// LifecycleLog is likewise bounded to safe identifiers and canonical error
// codes. Count is an operational aggregate, never request content.
type LifecycleLog struct {
	Event     LifecycleEvent
	AccountID string
	Status    string
	ErrorCode domain.ErrorCode
	Count     int
}

func (l *Logger) Request(record RequestLog) {
	if record.Outcome != RequestOutcomeSuccess && record.Outcome != RequestOutcomeFailure {
		return
	}
	level := LogLevelInfo
	if record.Outcome == RequestOutcomeFailure {
		level = LogLevelWarn
	}
	l.write(level, structuredLog{
		Event:            "runtime.request",
		RequestID:        requiredSafeIdentifier(record.RequestID),
		Engine:           domain.EngineGeminiWebReverse,
		AccountID:        requiredSafeIdentifier(record.AccountID),
		RequestedModel:   requiredSafeIdentifier(record.RequestedModel),
		ResolvedModel:    requiredSafeIdentifier(record.ResolvedModel),
		ProtocolProfile:  requiredSafeIdentifier(record.ProtocolProfile),
		Stream:           boolPointer(record.Stream),
		Status:           stringPointer(string(record.Outcome)),
		LatencyMS:        int64Pointer(durationMilliseconds(record.Latency)),
		UpstreamAttempts: intPointer(nonNegative(record.UpstreamAttempts)),
		ErrorCode:        optionalErrorCode(record.ErrorCode),
	})
}

func (l *Logger) HTTP(record HTTPLog) {
	l.write(LogLevelInfo, structuredLog{
		Event:      "internal.http_request",
		RequestID:  requiredSafeIdentifier(record.RequestID),
		Engine:     domain.EngineGeminiWebReverse,
		HTTPMethod: stringPointer(normalizeHTTPMethod(record.Method)),
		Route:      stringPointer(normalizeRoute(record.Route)),
		HTTPStatus: intPointer(record.StatusCode),
		LatencyMS:  int64Pointer(durationMilliseconds(record.Latency)),
	})
}

func (l *Logger) Lifecycle(record LifecycleLog) {
	if !knownLifecycleEvent(record.Event) {
		return
	}
	level := LogLevelInfo
	if record.Status == "unavailable" || record.Status == "failed" || record.Event == LifecycleBuildLabelOverrideActive {
		level = LogLevelWarn
	}
	l.write(level, structuredLog{
		Event:     string(record.Event),
		Engine:    domain.EngineGeminiWebReverse,
		AccountID: optionalSafeIdentifier(record.AccountID),
		Status:    stringPointer(normalizeLifecycleStatus(record.Status)),
		ErrorCode: optionalErrorCode(record.ErrorCode),
		Count:     intPointer(nonNegative(record.Count)),
	})
}

type structuredLog struct {
	Timestamp        time.Time         `json:"timestamp"`
	Level            LogLevel          `json:"level"`
	Event            string            `json:"event"`
	InstanceID       *string           `json:"instance_id,omitempty"`
	RequestID        *string           `json:"request_id,omitempty"`
	Engine           domain.Engine     `json:"engine"`
	AccountID        *string           `json:"account_id,omitempty"`
	RequestedModel   *string           `json:"requested_model,omitempty"`
	ResolvedModel    *string           `json:"resolved_model,omitempty"`
	ProtocolProfile  *string           `json:"protocol_profile,omitempty"`
	Stream           *bool             `json:"stream,omitempty"`
	Status           *string           `json:"status,omitempty"`
	LatencyMS        *int64            `json:"latency_ms,omitempty"`
	UpstreamAttempts *int              `json:"upstream_attempts,omitempty"`
	ErrorCode        *domain.ErrorCode `json:"error_code,omitempty"`
	HTTPMethod       *string           `json:"http_method,omitempty"`
	Route            *string           `json:"route,omitempty"`
	HTTPStatus       *int              `json:"http_status,omitempty"`
	Count            *int              `json:"count,omitempty"`
}

func (l *Logger) write(level LogLevel, entry structuredLog) {
	if l == nil || l.sink == nil || !l.enabled(level) {
		return
	}
	entry.Timestamp = l.now().UTC()
	entry.Level = level
	entry.InstanceID = optionalSafeIdentifier(l.instanceID)
	encoded, err := json.Marshal(entry)
	if err != nil {
		return
	}
	l.sink.Print(string(encoded))
}

func (l *Logger) enabled(level LogLevel) bool {
	return logLevelRank(level) >= logLevelRank(l.level)
}

func logLevelRank(level LogLevel) int {
	switch level {
	case LogLevelDebug:
		return 0
	case LogLevelInfo:
		return 1
	case LogLevelWarn:
		return 2
	case LogLevelError:
		return 3
	default:
		return 4
	}
}

func knownLifecycleEvent(event LifecycleEvent) bool {
	switch event {
	case LifecycleRuntimeInitialized, LifecycleStartupBlocked, LifecycleStoppedWithError, LifecycleCredentialUnavailable, LifecycleSessionUnavailable, LifecycleModelDiscoveryUnavailable, LifecycleBuildLabelOverrideActive:
		return true
	default:
		return false
	}
}

func normalizeHTTPMethod(value string) string {
	switch value {
	case "GET", "POST":
		return value
	default:
		return "other"
	}
}

func normalizeRoute(value string) string {
	switch value {
	case "generate", "generate_stream", "cancel", "models", "accounts", "health_live", "health_ready", "health_providers", "admin_refresh", "admin_reload":
		return value
	default:
		return "unknown"
	}
}

func normalizeLifecycleStatus(value string) string {
	switch value {
	case "ready", "unavailable", "failed", "initialized", "configured":
		return value
	default:
		return ""
	}
}

func durationMilliseconds(value time.Duration) int64 {
	if value <= 0 {
		return 0
	}
	return value.Milliseconds()
}

func nonNegative(value int) int {
	if value < 0 {
		return 0
	}
	return value
}

func requiredSafeIdentifier(value string) *string {
	safe := safeIdentifier(value)
	return &safe
}

func optionalSafeIdentifier(value string) *string {
	safe := safeIdentifier(value)
	if safe == "" {
		return nil
	}
	return &safe
}

func safeIdentifier(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if len(value) > 128 {
		return "invalid"
	}
	for _, character := range value {
		if (character >= 'a' && character <= 'z') ||
			(character >= 'A' && character <= 'Z') ||
			(character >= '0' && character <= '9') ||
			character == '-' || character == '_' || character == '.' ||
			character == ':' || character == '/' || character == '@' {
			continue
		}
		return "invalid"
	}
	return value
}

func optionalErrorCode(code domain.ErrorCode) *domain.ErrorCode {
	if code == "" {
		return nil
	}
	normalized := normalizeErrorCode(code)
	return &normalized
}

func normalizeErrorCode(code domain.ErrorCode) domain.ErrorCode {
	switch code {
	case domain.ErrorInvalidRequest,
		domain.ErrorAuthenticationFailed,
		domain.ErrorCredentialExpired,
		domain.ErrorSessionBootstrapFailed,
		domain.ErrorSessionRefreshFailed,
		domain.ErrorModelNotAvailable,
		domain.ErrorAccountUnavailable,
		domain.ErrorAccountOverloaded,
		domain.ErrorUpstreamRateLimited,
		domain.ErrorUpstreamForbidden,
		domain.ErrorUpstreamProtocolChanged,
		domain.ErrorUpstreamTimeout,
		domain.ErrorStreamDecodeFailed,
		domain.ErrorUploadFailed,
		domain.ErrorMediaFetchFailed,
		domain.ErrorConversationStateInvalid,
		domain.ErrorToolParseFailed,
		domain.ErrorInternal:
		return code
	default:
		return domain.ErrorInternal
	}
}

func stringPointer(value string) *string { return &value }

func boolPointer(value bool) *bool { return &value }

func int64Pointer(value int64) *int64 { return &value }

func intPointer(value int) *int { return &value }
