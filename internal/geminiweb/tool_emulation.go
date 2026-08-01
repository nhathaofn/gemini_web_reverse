package geminiweb

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"gemini-web-runtime/internal/domain"
)

const (
	defaultMaxToolDeclarations     = 16
	defaultMaxToolDescriptionBytes = 1024
	defaultMaxToolSchemaBytes      = 32 * 1024
	defaultMaxToolSchemaDepth      = 16
	defaultMaxToolCalls            = 16
	defaultMaxToolEnvelopeBytes    = 128 * 1024
	defaultMaxToolArgumentsBytes   = 64 * 1024
	defaultMaxToolArgumentsDepth   = 16
	toolNonceBytes                 = 32
	toolFailureInvalidDeclaration  = "invalid_tool_declaration"
	toolFailureEnvelopeInvalid     = "tool_envelope_invalid"
	toolFailureNonceMismatch       = "tool_nonce_mismatch"
	toolFailureNotAllowed          = "tool_not_allowed"
	toolFailureArgumentsInvalid    = "tool_arguments_invalid"
	toolFailureSchemaInvalid       = "tool_schema_validation_failed"
)

// ToolEmulationConfig is request-validation policy for the one Gemini Web
// reverse runtime. It controls prompt emulation only; it is not a tool
// provider, registry, or executor configuration.
type ToolEmulationConfig struct {
	Enabled             bool
	RequireRequestOptIn bool
	StrictEnvelope      bool
	MaxDeclarations     int
	MaxDescriptionBytes int
	MaxSchemaBytes      int
	MaxSchemaDepth      int
	MaxCalls            int
	MaxEnvelopeBytes    int
	MaxArgumentsBytes   int
	MaxArgumentsDepth   int
}

type normalizedToolEmulationConfig struct {
	enabled             bool
	requireRequestOptIn bool
	strictEnvelope      bool
	maxDeclarations     int
	maxDescriptionBytes int
	maxSchemaBytes      int
	maxSchemaDepth      int
	maxCalls            int
	maxEnvelopeBytes    int
	maxArgumentsBytes   int
	maxArgumentsDepth   int
}

func defaultToolEmulationConfig() normalizedToolEmulationConfig {
	return normalizedToolEmulationConfig{
		requireRequestOptIn: true,
		strictEnvelope:      true,
		maxDeclarations:     defaultMaxToolDeclarations,
		maxDescriptionBytes: defaultMaxToolDescriptionBytes,
		maxSchemaBytes:      defaultMaxToolSchemaBytes,
		maxSchemaDepth:      defaultMaxToolSchemaDepth,
		maxCalls:            defaultMaxToolCalls,
		maxEnvelopeBytes:    defaultMaxToolEnvelopeBytes,
		maxArgumentsBytes:   defaultMaxToolArgumentsBytes,
		maxArgumentsDepth:   defaultMaxToolArgumentsDepth,
	}
}

func normalizeToolEmulationConfig(config ToolEmulationConfig) (normalizedToolEmulationConfig, error) {
	normalized := defaultToolEmulationConfig()
	normalized.enabled = config.Enabled
	if config.MaxDeclarations < 0 || config.MaxDescriptionBytes < 0 || config.MaxSchemaBytes < 0 ||
		config.MaxSchemaDepth < 0 || config.MaxCalls < 0 || config.MaxEnvelopeBytes < 0 ||
		config.MaxArgumentsBytes < 0 || config.MaxArgumentsDepth < 0 {
		return normalizedToolEmulationConfig{}, fmt.Errorf("tool emulation limits must not be negative")
	}
	if config.MaxDeclarations != 0 {
		normalized.maxDeclarations = config.MaxDeclarations
	}
	if config.MaxDescriptionBytes != 0 {
		normalized.maxDescriptionBytes = config.MaxDescriptionBytes
	}
	if config.MaxSchemaBytes != 0 {
		normalized.maxSchemaBytes = config.MaxSchemaBytes
	}
	if config.MaxSchemaDepth != 0 {
		normalized.maxSchemaDepth = config.MaxSchemaDepth
	}
	if config.MaxCalls != 0 {
		normalized.maxCalls = config.MaxCalls
	}
	if config.MaxEnvelopeBytes != 0 {
		normalized.maxEnvelopeBytes = config.MaxEnvelopeBytes
	}
	if config.MaxArgumentsBytes != 0 {
		normalized.maxArgumentsBytes = config.MaxArgumentsBytes
	}
	if config.MaxArgumentsDepth != 0 {
		normalized.maxArgumentsDepth = config.MaxArgumentsDepth
	}
	if config.RequireRequestOptIn {
		normalized.requireRequestOptIn = true
	}
	if config.StrictEnvelope {
		normalized.strictEnvelope = true
	}
	return normalized, nil
}

// ToolEmulationError carries only a stable classification and safe reason.
// It never stores a prompt, schema, model response, token, or credential.
type ToolEmulationError struct {
	Code   domain.ErrorCode
	Reason string
}

func (e *ToolEmulationError) Error() string {
	if e == nil {
		return "Gemini Web tool emulation failed"
	}
	return "Gemini Web tool emulation failed: " + string(e.Code)
}

func toolDeclarationError(reason string) error {
	return &ToolEmulationError{Code: domain.ErrorInvalidRequest, Reason: reason}
}

func toolParseError(reason string) error {
	return &ToolEmulationError{Code: domain.ErrorToolParseFailed, Reason: reason}
}

type validatedToolDeclaration struct {
	name        string
	description string
	schemaJSON  json.RawMessage
	schema      *toolSchema
}

// ToolRequestPlan is immutable request-local state shared by reverse retries
// and output parsing. Its nonce is generated once per request and is never
// accepted from a caller or surfaced in canonical output.
type ToolRequestPlan struct {
	nonce        string
	declarations []validatedToolDeclaration
	byName       map[string]validatedToolDeclaration
	config       normalizedToolEmulationConfig
}

func (p *ToolRequestPlan) Enabled() bool {
	return p != nil && len(p.declarations) > 0
}

func (p *ToolRequestPlan) nonceValue() string {
	if p == nil {
		return ""
	}
	return p.nonce
}

func (p *ToolRequestPlan) declaration(name string) (validatedToolDeclaration, bool) {
	if p == nil {
		return validatedToolDeclaration{}, false
	}
	declaration, found := p.byName[name]
	return declaration, found
}

// ValidateToolEmulationRequest performs deterministic declaration validation
// without allocating a nonce. The streaming HTTP handler uses it before it
// commits an SSE response. A request that explicitly opts in but has no
// declarations remains text-only and is valid regardless of the feature flag.
func ValidateToolEmulationRequest(request domain.GenerateRequest, config ToolEmulationConfig) error {
	_, _, err := validateToolEmulationRequest(request, config)
	return err
}

// PrepareToolEmulation validates the approved CP-001 request surface and
// creates the one nonce-bound plan used by the concrete reverse call. A true
// opt-in with no declarations remains text-only and does not create a tool.
func PrepareToolEmulation(request domain.GenerateRequest, config ToolEmulationConfig) (*ToolRequestPlan, error) {
	normalized, declarations, err := validateToolEmulationRequest(request, config)
	if err != nil {
		return nil, err
	}
	if len(declarations) == 0 {
		return nil, nil
	}
	nonce, err := newToolNonce()
	if err != nil {
		return nil, &ToolEmulationError{Code: domain.ErrorInternal, Reason: "could not allocate request tool nonce"}
	}
	byName := make(map[string]validatedToolDeclaration, len(declarations))
	for _, declaration := range declarations {
		byName[declaration.name] = declaration
	}
	return &ToolRequestPlan{
		nonce:        nonce,
		declarations: declarations,
		byName:       byName,
		config:       normalized,
	}, nil
}

func validateToolEmulationRequest(request domain.GenerateRequest, config ToolEmulationConfig) (normalizedToolEmulationConfig, []validatedToolDeclaration, error) {
	if err := request.Validate(); err != nil {
		return normalizedToolEmulationConfig{}, nil, err
	}
	if len(request.Tools) == 0 {
		if requestContainsToolHistory(request.Input) {
			return normalizedToolEmulationConfig{}, nil, toolDeclarationError(toolFailureInvalidDeclaration)
		}
		return normalizedToolEmulationConfig{}, nil, nil
	}
	if !request.Options.AllowEmulatedTool {
		return normalizedToolEmulationConfig{}, nil, toolDeclarationError(toolFailureInvalidDeclaration)
	}
	normalized, err := normalizeToolEmulationConfig(config)
	if err != nil {
		return normalizedToolEmulationConfig{}, nil, toolDeclarationError(toolFailureInvalidDeclaration)
	}
	if !normalized.enabled {
		return normalizedToolEmulationConfig{}, nil, toolDeclarationError(toolFailureInvalidDeclaration)
	}
	if !normalized.requireRequestOptIn || !normalized.strictEnvelope {
		return normalizedToolEmulationConfig{}, nil, toolDeclarationError(toolFailureInvalidDeclaration)
	}
	validator := ToolDeclarationValidator{config: normalized}
	declarations, err := validator.Validate(request.Tools)
	if err != nil {
		return normalizedToolEmulationConfig{}, nil, err
	}
	return normalized, declarations, nil
}

func requestContainsToolHistory(input []domain.Message) bool {
	for _, message := range input {
		for _, part := range message.Parts {
			if part.Type == domain.PartTypeToolCall || part.Type == domain.PartTypeToolResult {
				return true
			}
		}
	}
	return false
}

func newToolNonce() (string, error) {
	value := make([]byte, toolNonceBytes)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return hex.EncodeToString(value), nil
}

// ToolDeclarationValidator validates only caller-supplied declarations for a
// single request. It is intentionally not a shared registry.
type ToolDeclarationValidator struct {
	config normalizedToolEmulationConfig
}

func (v ToolDeclarationValidator) Validate(definitions []domain.ToolDefinition) ([]validatedToolDeclaration, error) {
	if len(definitions) == 0 {
		return nil, toolDeclarationError(toolFailureInvalidDeclaration)
	}
	if len(definitions) > v.config.maxDeclarations {
		return nil, toolDeclarationError(toolFailureInvalidDeclaration)
	}
	validated := make([]validatedToolDeclaration, 0, len(definitions))
	seen := make(map[string]struct{}, len(definitions))
	for index, definition := range definitions {
		if err := definition.Validate("tools[" + fmt.Sprint(index) + "]"); err != nil {
			return nil, toolDeclarationError(toolFailureInvalidDeclaration)
		}
		if len(definition.Description) > v.config.maxDescriptionBytes {
			return nil, toolDeclarationError(toolFailureInvalidDeclaration)
		}
		if len(definition.InputSchema) > v.config.maxSchemaBytes {
			return nil, toolDeclarationError(toolFailureInvalidDeclaration)
		}
		if _, found := seen[definition.Name]; found {
			return nil, toolDeclarationError(toolFailureInvalidDeclaration)
		}
		seen[definition.Name] = struct{}{}
		var compactSchema bytes.Buffer
		if err := json.Compact(&compactSchema, definition.InputSchema); err != nil {
			return nil, toolDeclarationError(toolFailureInvalidDeclaration)
		}
		schema, err := parseToolSchema(compactSchema.Bytes(), v.config.maxSchemaDepth)
		if err != nil {
			return nil, toolDeclarationError(toolFailureInvalidDeclaration)
		}
		validated = append(validated, validatedToolDeclaration{
			name:        definition.Name,
			description: strings.TrimSpace(definition.Description),
			schemaJSON:  append(json.RawMessage(nil), compactSchema.Bytes()...),
			schema:      schema,
		})
	}
	return validated, nil
}

func (p *ToolRequestPlan) matchesRequest(request domain.GenerateRequest) bool {
	if p == nil {
		return len(request.Tools) == 0
	}
	if !request.Options.AllowEmulatedTool || len(request.Tools) != len(p.declarations) {
		return false
	}
	for index, definition := range request.Tools {
		declaration := p.declarations[index]
		if definition.Name != declaration.name || strings.TrimSpace(definition.Description) != declaration.description {
			return false
		}
		var compactSchema bytes.Buffer
		if err := json.Compact(&compactSchema, definition.InputSchema); err != nil || !bytes.Equal(compactSchema.Bytes(), declaration.schemaJSON) {
			return false
		}
	}
	return true
}
