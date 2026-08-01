package contract

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"gemini-web-runtime/internal/domain"
)

func TestOpenAPIContractCompiles(t *testing.T) {
	document := loadOpenAPIDocument(t)
	if got, want := stringValue(t, document, "openapi"), "3.1.0"; got != want {
		t.Fatalf("openapi version = %q, want %q", got, want)
	}

	components := objectValue(t, document, "components")
	schemas := objectValue(t, components, "schemas")
	parameters := objectValue(t, components, "parameters")
	validateReferences(t, document, schemas, parameters, "$")

	expectedPaths := []string{
		"/internal/v1/accounts",
		"/internal/v1/admin/accounts/{account_id}/refresh",
		"/internal/v1/admin/accounts/{account_id}/reload-credentials",
		"/internal/v1/generate",
		"/internal/v1/generate/stream",
		"/internal/v1/health/live",
		"/internal/v1/health/providers",
		"/internal/v1/health/ready",
		"/internal/v1/models",
		"/internal/v1/requests/{request_id}/cancel",
	}
	paths := objectValue(t, document, "paths")
	actualPaths := mapKeys(paths)
	if !reflect.DeepEqual(actualPaths, expectedPaths) {
		t.Fatalf("paths = %v, want %v", actualPaths, expectedPaths)
	}
	for _, path := range actualPaths {
		if !strings.HasPrefix(path, "/internal/v1/") {
			t.Fatalf("non-internal route exposed: %s", path)
		}
	}
}

func TestOpenAPIContractLocksEngineAndRequestSurface(t *testing.T) {
	document := loadOpenAPIDocument(t)
	schemas := objectValue(t, objectValue(t, document, "components"), "schemas")

	engine := objectValue(t, schemas, "Engine")
	enum := arrayValue(t, engine, "enum")
	if len(enum) != 1 || enum[0] != string(domain.EngineGeminiWebReverse) {
		t.Fatalf("Engine enum = %v, want only %q", enum, domain.EngineGeminiWebReverse)
	}

	request := objectValue(t, schemas, "GenerateRequest")
	if additional, ok := request["additionalProperties"].(bool); !ok || additional {
		t.Fatalf("GenerateRequest.additionalProperties = %v, want false", request["additionalProperties"])
	}
	properties := objectValue(t, request, "properties")
	for _, forbidden := range []string{
		"cookie",
		"cookies",
		"authorization",
		"sapisid",
		"sapisidhash",
		"credential",
		"provider",
		"engine",
		"tool_choice",
	} {
		if _, found := properties[forbidden]; found {
			t.Fatalf("GenerateRequest exposes forbidden property %q", forbidden)
		}
	}

	for _, field := range jsonFieldNames(reflect.TypeOf(domain.GenerateRequest{})) {
		if _, found := properties[field]; !found {
			t.Fatalf("GenerateRequest JSON field %q is absent from OpenAPI", field)
		}
	}
	tools := objectValue(t, properties, "tools")
	if got, want := tools["type"], any("array"); got != want {
		t.Fatalf("GenerateRequest.tools.type = %#v, want %q", got, want)
	}
	toolDefinition := objectValue(t, schemas, "ToolDefinition")
	toolProperties := objectValue(t, toolDefinition, "properties")
	for _, required := range []string{"name", "input_schema"} {
		if _, found := toolProperties[required]; !found {
			t.Fatalf("ToolDefinition property %q is missing", required)
		}
	}
	if _, found := toolProperties["tool_choice"]; found {
		t.Fatal("ToolDefinition must not introduce tool_choice")
	}
	partVariants := arrayValue(t, objectValue(t, schemas, "Part"), "oneOf")
	if got, want := len(partVariants), 5; got != want {
		t.Fatalf("Part oneOf variants = %d, want %d", got, want)
	}
	for index, variant := range partVariants {
		variantObject, ok := variant.(map[string]any)
		if !ok {
			t.Fatalf("Part variant %d = %T, want object", index, variant)
		}
		if additional, ok := variantObject["additionalProperties"].(bool); !ok || additional {
			t.Fatalf("Part variant %d additionalProperties = %v, want false", index, variantObject["additionalProperties"])
		}
	}
	assertNoForbiddenSchemaProperties(t, schemas)
}

func TestOpenAPIEventAndErrorTaxonomyMatchDomain(t *testing.T) {
	document := loadOpenAPIDocument(t)
	schemas := objectValue(t, objectValue(t, document, "components"), "schemas")

	eventTypes := arrayValue(t, objectValue(t, schemas, "EventType"), "enum")
	expectedEventTypes := []any{
		string(domain.EventResponseStarted),
		string(domain.EventModelResolved),
		string(domain.EventTextDelta),
		string(domain.EventThoughtDelta),
		string(domain.EventToolCallDetected),
		string(domain.EventMediaGenerated),
		string(domain.EventConversationUpdated),
		string(domain.EventUsageUpdated),
		string(domain.EventResponseCompleted),
		string(domain.EventResponseFailed),
	}
	if !reflect.DeepEqual(eventTypes, expectedEventTypes) {
		t.Fatalf("EventType enum = %v, want %v", eventTypes, expectedEventTypes)
	}

	errorCodes := arrayValue(t, objectValue(t, schemas, "ErrorCode"), "enum")
	expectedErrorCodes := []any{
		string(domain.ErrorInvalidRequest),
		string(domain.ErrorAuthenticationFailed),
		string(domain.ErrorCredentialExpired),
		string(domain.ErrorSessionBootstrapFailed),
		string(domain.ErrorSessionRefreshFailed),
		string(domain.ErrorModelNotAvailable),
		string(domain.ErrorAccountUnavailable),
		string(domain.ErrorAccountOverloaded),
		string(domain.ErrorUpstreamRateLimited),
		string(domain.ErrorUpstreamForbidden),
		string(domain.ErrorUpstreamProtocolChanged),
		string(domain.ErrorUpstreamTimeout),
		string(domain.ErrorStreamDecodeFailed),
		string(domain.ErrorUploadFailed),
		string(domain.ErrorMediaFetchFailed),
		string(domain.ErrorConversationStateInvalid),
		string(domain.ErrorToolParseFailed),
		string(domain.ErrorInternal),
	}
	if !reflect.DeepEqual(errorCodes, expectedErrorCodes) {
		t.Fatalf("ErrorCode enum = %v, want %v", errorCodes, expectedErrorCodes)
	}
}

func TestOpenAPIResponseIdentityAndFinishReasonAreOptionalStrings(t *testing.T) {
	document := loadOpenAPIDocument(t)
	schemas := objectValue(t, objectValue(t, document, "components"), "schemas")

	conversation := objectValue(t, schemas, "ConversationState")
	conversationProperties := objectValue(t, conversation, "properties")
	assertOptionalStringProperty(t, conversation, conversationProperties, "response_id")

	event := objectValue(t, schemas, "Event")
	eventProperties := objectValue(t, event, "properties")
	assertOptionalStringProperty(t, event, eventProperties, "finish_reason")
}

func assertOptionalStringProperty(t *testing.T, schema, properties map[string]any, field string) {
	t.Helper()
	property := objectValue(t, properties, field)
	if got, want := property["type"], "string"; got != want {
		t.Fatalf("%s.type = %#v, want %q", field, got, want)
	}
	if _, nullable := property["nullable"]; nullable {
		t.Fatalf("%s must use omission rather than nullable representation", field)
	}
	for _, required := range arrayValue(t, schema, "required") {
		if required == field {
			t.Fatalf("%s unexpectedly appears in required fields", field)
		}
	}
}

func loadOpenAPIDocument(t *testing.T) map[string]any {
	t.Helper()
	path := filepath.Join(projectRoot(t), "api", "internal-v1.openapi.yaml")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%q) error = %v", path, err)
	}

	// JSON is a YAML subset, so this is a standards-valid YAML serialization
	// that can be compiled with the Go standard library and no runtime SDK.
	var document map[string]any
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatalf("OpenAPI document is not JSON-compatible YAML: %v", err)
	}
	return document
}

func validateReferences(t *testing.T, node any, schemas, parameters map[string]any, location string) {
	t.Helper()
	switch value := node.(type) {
	case map[string]any:
		if reference, ok := value["$ref"].(string); ok {
			switch {
			case strings.HasPrefix(reference, "#/components/schemas/"):
				name := strings.TrimPrefix(reference, "#/components/schemas/")
				if _, found := schemas[name]; !found {
					t.Fatalf("%s references missing schema %q", location, name)
				}
			case strings.HasPrefix(reference, "#/components/parameters/"):
				name := strings.TrimPrefix(reference, "#/components/parameters/")
				if _, found := parameters[name]; !found {
					t.Fatalf("%s references missing parameter %q", location, name)
				}
			default:
				t.Fatalf("%s has unsupported reference %q", location, reference)
			}
		}
		for _, key := range mapKeys(value) {
			validateReferences(t, value[key], schemas, parameters, location+"."+key)
		}
	case []any:
		for index, item := range value {
			validateReferences(t, item, schemas, parameters, fmt.Sprintf("%s[%d]", location, index))
		}
	}
}

func assertNoForbiddenSchemaProperties(t *testing.T, schemas map[string]any) {
	t.Helper()
	for _, schemaName := range mapKeys(schemas) {
		assertNoForbiddenPropertiesInNode(t, schemas[schemaName], "schemas."+schemaName)
	}
}

func assertNoForbiddenPropertiesInNode(t *testing.T, node any, location string) {
	t.Helper()
	switch value := node.(type) {
	case map[string]any:
		if properties, ok := value["properties"].(map[string]any); ok {
			for _, field := range []string{
				"cookie",
				"cookies",
				"authorization",
				"sapisid",
				"sapisidhash",
				"credential",
				"provider",
			} {
				if _, found := properties[field]; found {
					t.Fatalf("%s exposes forbidden property %q", location, field)
				}
			}
		}
		for _, key := range mapKeys(value) {
			assertNoForbiddenPropertiesInNode(t, value[key], location+"."+key)
		}
	case []any:
		for index, item := range value {
			assertNoForbiddenPropertiesInNode(t, item, fmt.Sprintf("%s[%d]", location, index))
		}
	}
}

func jsonFieldNames(valueType reflect.Type) []string {
	fields := make([]string, 0, valueType.NumField())
	for index := 0; index < valueType.NumField(); index++ {
		field := valueType.Field(index)
		name := strings.Split(field.Tag.Get("json"), ",")[0]
		if name != "" && name != "-" {
			fields = append(fields, name)
		}
	}
	return fields
}

func projectRoot(t *testing.T) string {
	t.Helper()
	current, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd() error = %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(current, "go.mod")); err == nil {
			return current
		}
		parent := filepath.Dir(current)
		if parent == current {
			t.Fatal("could not find project root")
		}
		current = parent
	}
}

func objectValue(t *testing.T, object map[string]any, key string) map[string]any {
	t.Helper()
	value, found := object[key]
	if !found {
		t.Fatalf("missing object key %q", key)
	}
	result, ok := value.(map[string]any)
	if !ok {
		t.Fatalf("%q = %T, want object", key, value)
	}
	return result
}

func arrayValue(t *testing.T, object map[string]any, key string) []any {
	t.Helper()
	value, found := object[key]
	if !found {
		t.Fatalf("missing array key %q", key)
	}
	result, ok := value.([]any)
	if !ok {
		t.Fatalf("%q = %T, want array", key, value)
	}
	return result
}

func stringValue(t *testing.T, object map[string]any, key string) string {
	t.Helper()
	value, found := object[key]
	if !found {
		t.Fatalf("missing string key %q", key)
	}
	result, ok := value.(string)
	if !ok {
		t.Fatalf("%q = %T, want string", key, value)
	}
	return result
}

func mapKeys(values map[string]any) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
