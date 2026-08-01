package geminiweb

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"regexp"
	"strconv"
	"unicode/utf8"
)

// toolSchema is a bounded, strict JSON Schema profile sufficient for the
// approved tool declaration contract. Unsupported keywords are rejected at
// declaration time rather than silently ignored while validating model output.
type toolSchema struct {
	typeName             string
	properties           map[string]*toolSchema
	required             map[string]struct{}
	additionalProperties bool
	items                *toolSchema
	enum                 []any
	minLength            *int
	maxLength            *int
	minItems             *int
	maxItems             *int
	minimum              *big.Rat
	maximum              *big.Rat
	pattern              *regexp.Regexp
}

func parseToolSchema(raw []byte, maxDepth int) (*toolSchema, error) {
	value, err := decodeStrictJSON(raw)
	if err != nil {
		return nil, err
	}
	if err := validateJSONDepth(value, 1, maxDepth); err != nil {
		return nil, err
	}
	object, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("schema root is not an object")
	}
	schema, err := parseToolSchemaNode(object, 1, maxDepth)
	if err != nil {
		return nil, err
	}
	if schema.typeName != "object" {
		return nil, fmt.Errorf("tool input schema root must have type object")
	}
	return schema, nil
}

func decodeStrictJSON(raw []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}
	var extra any
	if err := decoder.Decode(&extra); err == nil {
		return nil, fmt.Errorf("JSON contains multiple values")
	} else if err != io.EOF {
		return nil, err
	}
	return value, nil
}

func validateJSONDepth(value any, depth, maxDepth int) error {
	if depth > maxDepth {
		return fmt.Errorf("JSON nesting exceeds the configured limit")
	}
	switch typed := value.(type) {
	case map[string]any:
		for _, child := range typed {
			if err := validateJSONDepth(child, depth+1, maxDepth); err != nil {
				return err
			}
		}
	case []any:
		for _, child := range typed {
			if err := validateJSONDepth(child, depth+1, maxDepth); err != nil {
				return err
			}
		}
	}
	return nil
}

func parseToolSchemaNode(raw map[string]any, depth, maxDepth int) (*toolSchema, error) {
	if depth > maxDepth {
		return nil, fmt.Errorf("schema nesting exceeds the configured limit")
	}
	allowed := map[string]struct{}{
		"$schema": {}, "title": {}, "description": {}, "type": {}, "properties": {},
		"required": {}, "additionalProperties": {}, "items": {}, "enum": {},
		"minLength": {}, "maxLength": {}, "minItems": {}, "maxItems": {},
		"minimum": {}, "maximum": {}, "pattern": {},
	}
	for key := range raw {
		if _, found := allowed[key]; !found {
			return nil, fmt.Errorf("schema uses unsupported keyword %s", key)
		}
	}
	for _, annotation := range []string{"$schema", "title", "description"} {
		if value, found := raw[annotation]; found {
			if _, ok := value.(string); !ok {
				return nil, fmt.Errorf("schema annotation %s must be a string", annotation)
			}
		}
	}
	typeName, ok := raw["type"].(string)
	if !ok || typeName == "" {
		return nil, fmt.Errorf("schema type is required")
	}
	schema := &toolSchema{
		typeName:             typeName,
		additionalProperties: true,
	}
	switch typeName {
	case "object", "array", "string", "integer", "number", "boolean", "null":
	default:
		return nil, fmt.Errorf("schema type is unsupported")
	}
	if value, found := raw["enum"]; found {
		enum, ok := value.([]any)
		if !ok || len(enum) == 0 {
			return nil, fmt.Errorf("schema enum must be a nonempty array")
		}
		if err := validateJSONDepth(enum, depth+1, maxDepth); err != nil {
			return nil, err
		}
		schema.enum = append([]any(nil), enum...)
	}

	switch typeName {
	case "object":
		if err := parseObjectSchema(schema, raw, depth, maxDepth); err != nil {
			return nil, err
		}
	case "array":
		if err := parseArraySchema(schema, raw, depth, maxDepth); err != nil {
			return nil, err
		}
	case "string":
		if err := parseStringSchema(schema, raw); err != nil {
			return nil, err
		}
	case "integer", "number":
		if err := parseNumericSchema(schema, raw); err != nil {
			return nil, err
		}
	}
	if err := rejectIncompatibleSchemaKeywords(typeName, raw); err != nil {
		return nil, err
	}
	return schema, nil
}

func parseObjectSchema(schema *toolSchema, raw map[string]any, depth, maxDepth int) error {
	if value, found := raw["properties"]; found {
		properties, ok := value.(map[string]any)
		if !ok {
			return fmt.Errorf("schema properties must be an object")
		}
		schema.properties = make(map[string]*toolSchema, len(properties))
		for name, rawProperty := range properties {
			propertyObject, ok := rawProperty.(map[string]any)
			if !ok {
				return fmt.Errorf("schema property must be an object")
			}
			property, err := parseToolSchemaNode(propertyObject, depth+1, maxDepth)
			if err != nil {
				return err
			}
			schema.properties[name] = property
		}
	}
	if value, found := raw["required"]; found {
		required, ok := value.([]any)
		if !ok {
			return fmt.Errorf("schema required must be an array")
		}
		schema.required = make(map[string]struct{}, len(required))
		for _, item := range required {
			name, ok := item.(string)
			if !ok || name == "" {
				return fmt.Errorf("schema required entries must be nonempty strings")
			}
			if _, found := schema.required[name]; found {
				return fmt.Errorf("schema required entries must be unique")
			}
			schema.required[name] = struct{}{}
		}
	}
	if value, found := raw["additionalProperties"]; found {
		allowed, ok := value.(bool)
		if !ok {
			return fmt.Errorf("schema additionalProperties must be a boolean")
		}
		schema.additionalProperties = allowed
	}
	return nil
}

func parseArraySchema(schema *toolSchema, raw map[string]any, depth, maxDepth int) error {
	if value, found := raw["items"]; found {
		items, ok := value.(map[string]any)
		if !ok {
			return fmt.Errorf("schema items must be an object")
		}
		parsed, err := parseToolSchemaNode(items, depth+1, maxDepth)
		if err != nil {
			return err
		}
		schema.items = parsed
	}
	minItems, err := schemaNonNegativeInteger(raw, "minItems")
	if err != nil {
		return err
	}
	maxItems, err := schemaNonNegativeInteger(raw, "maxItems")
	if err != nil {
		return err
	}
	if minItems != nil && maxItems != nil && *minItems > *maxItems {
		return fmt.Errorf("schema minItems exceeds maxItems")
	}
	schema.minItems, schema.maxItems = minItems, maxItems
	return nil
}

func parseStringSchema(schema *toolSchema, raw map[string]any) error {
	minLength, err := schemaNonNegativeInteger(raw, "minLength")
	if err != nil {
		return err
	}
	maxLength, err := schemaNonNegativeInteger(raw, "maxLength")
	if err != nil {
		return err
	}
	if minLength != nil && maxLength != nil && *minLength > *maxLength {
		return fmt.Errorf("schema minLength exceeds maxLength")
	}
	schema.minLength, schema.maxLength = minLength, maxLength
	if value, found := raw["pattern"]; found {
		pattern, ok := value.(string)
		if !ok {
			return fmt.Errorf("schema pattern must be a string")
		}
		compiled, err := regexp.Compile(pattern)
		if err != nil {
			return fmt.Errorf("schema pattern is invalid")
		}
		schema.pattern = compiled
	}
	return nil
}

func parseNumericSchema(schema *toolSchema, raw map[string]any) error {
	minimum, err := schemaRat(raw, "minimum")
	if err != nil {
		return err
	}
	maximum, err := schemaRat(raw, "maximum")
	if err != nil {
		return err
	}
	if minimum != nil && maximum != nil && minimum.Cmp(maximum) > 0 {
		return fmt.Errorf("schema minimum exceeds maximum")
	}
	schema.minimum, schema.maximum = minimum, maximum
	return nil
}

func schemaNonNegativeInteger(raw map[string]any, key string) (*int, error) {
	value, found := raw[key]
	if !found {
		return nil, nil
	}
	number, ok := value.(json.Number)
	if !ok {
		return nil, fmt.Errorf("schema %s must be a nonnegative integer", key)
	}
	parsed, err := strconv.Atoi(number.String())
	if err != nil || parsed < 0 {
		return nil, fmt.Errorf("schema %s must be a nonnegative integer", key)
	}
	return &parsed, nil
}

func schemaRat(raw map[string]any, key string) (*big.Rat, error) {
	value, found := raw[key]
	if !found {
		return nil, nil
	}
	number, ok := value.(json.Number)
	if !ok {
		return nil, fmt.Errorf("schema %s must be numeric", key)
	}
	parsed, ok := new(big.Rat).SetString(number.String())
	if !ok {
		return nil, fmt.Errorf("schema %s is not a supported JSON number", key)
	}
	return parsed, nil
}

func rejectIncompatibleSchemaKeywords(typeName string, raw map[string]any) error {
	allowed := map[string]map[string]struct{}{
		"object":  {"properties": {}, "required": {}, "additionalProperties": {}},
		"array":   {"items": {}, "minItems": {}, "maxItems": {}},
		"string":  {"minLength": {}, "maxLength": {}, "pattern": {}},
		"integer": {"minimum": {}, "maximum": {}},
		"number":  {"minimum": {}, "maximum": {}},
		"boolean": {},
		"null":    {},
	}
	common := map[string]struct{}{"$schema": {}, "title": {}, "description": {}, "type": {}, "enum": {}}
	for key := range raw {
		if _, found := common[key]; found {
			continue
		}
		if _, found := allowed[typeName][key]; !found {
			return fmt.Errorf("schema keyword %s is incompatible with its type", key)
		}
	}
	return nil
}

// ToolArgumentsValidator validates model-produced argument objects against
// the immutable declaration schema for the current request.
type ToolArgumentsValidator struct {
	plan *ToolRequestPlan
}

func (v ToolArgumentsValidator) Validate(name string, raw json.RawMessage) (json.RawMessage, error) {
	if v.plan == nil {
		return nil, toolParseError(toolFailureEnvelopeInvalid)
	}
	declaration, found := v.plan.declaration(name)
	if !found {
		return nil, toolParseError(toolFailureNotAllowed)
	}
	if len(raw) == 0 || len(raw) > v.plan.config.maxArgumentsBytes {
		return nil, toolParseError(toolFailureArgumentsInvalid)
	}
	value, err := decodeStrictJSON(raw)
	if err != nil {
		return nil, toolParseError(toolFailureArgumentsInvalid)
	}
	if err := validateJSONDepth(value, 1, v.plan.config.maxArgumentsDepth); err != nil {
		return nil, toolParseError(toolFailureArgumentsInvalid)
	}
	if _, ok := value.(map[string]any); !ok {
		return nil, toolParseError(toolFailureArgumentsInvalid)
	}
	if err := declaration.schema.validate(value, "arguments", 1, v.plan.config.maxArgumentsDepth); err != nil {
		return nil, toolParseError(toolFailureSchemaInvalid)
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, raw); err != nil {
		return nil, toolParseError(toolFailureArgumentsInvalid)
	}
	return append(json.RawMessage(nil), compact.Bytes()...), nil
}

func (s *toolSchema) validate(value any, path string, depth, maxDepth int) error {
	if s == nil || depth > maxDepth {
		return fmt.Errorf("schema validation nesting exceeds the configured limit")
	}
	if len(s.enum) > 0 && !schemaEnumContains(s.enum, value) {
		return fmt.Errorf("%s is not an allowed enum value", path)
	}
	switch s.typeName {
	case "object":
		object, ok := value.(map[string]any)
		if !ok {
			return fmt.Errorf("%s must be an object", path)
		}
		for name := range s.required {
			if _, found := object[name]; !found {
				return fmt.Errorf("%s is missing a required property", path)
			}
		}
		for name, child := range object {
			property, found := s.properties[name]
			if !found {
				if !s.additionalProperties {
					return fmt.Errorf("%s contains an additional property", path)
				}
				continue
			}
			if err := property.validate(child, path+"."+name, depth+1, maxDepth); err != nil {
				return err
			}
		}
	case "array":
		values, ok := value.([]any)
		if !ok {
			return fmt.Errorf("%s must be an array", path)
		}
		if s.minItems != nil && len(values) < *s.minItems {
			return fmt.Errorf("%s has too few items", path)
		}
		if s.maxItems != nil && len(values) > *s.maxItems {
			return fmt.Errorf("%s has too many items", path)
		}
		if s.items != nil {
			for index, child := range values {
				if err := s.items.validate(child, path+"["+strconv.Itoa(index)+"]", depth+1, maxDepth); err != nil {
					return err
				}
			}
		}
	case "string":
		text, ok := value.(string)
		if !ok {
			return fmt.Errorf("%s must be a string", path)
		}
		length := utf8.RuneCountInString(text)
		if s.minLength != nil && length < *s.minLength {
			return fmt.Errorf("%s is shorter than allowed", path)
		}
		if s.maxLength != nil && length > *s.maxLength {
			return fmt.Errorf("%s is longer than allowed", path)
		}
		if s.pattern != nil && !s.pattern.MatchString(text) {
			return fmt.Errorf("%s does not match the declared pattern", path)
		}
	case "integer":
		number, ok := value.(json.Number)
		if !ok {
			return fmt.Errorf("%s must be an integer", path)
		}
		if _, err := number.Int64(); err != nil {
			return fmt.Errorf("%s must be an integer", path)
		}
		if err := s.validateNumber(number, path); err != nil {
			return err
		}
	case "number":
		number, ok := value.(json.Number)
		if !ok {
			return fmt.Errorf("%s must be a number", path)
		}
		if err := s.validateNumber(number, path); err != nil {
			return err
		}
	case "boolean":
		if _, ok := value.(bool); !ok {
			return fmt.Errorf("%s must be a boolean", path)
		}
	case "null":
		if value != nil {
			return fmt.Errorf("%s must be null", path)
		}
	default:
		return fmt.Errorf("schema type is unsupported")
	}
	return nil
}

func (s *toolSchema) validateNumber(number json.Number, path string) error {
	parsed, ok := new(big.Rat).SetString(number.String())
	if !ok {
		return fmt.Errorf("%s is not a supported JSON number", path)
	}
	if s.minimum != nil && parsed.Cmp(s.minimum) < 0 {
		return fmt.Errorf("%s is below the declared minimum", path)
	}
	if s.maximum != nil && parsed.Cmp(s.maximum) > 0 {
		return fmt.Errorf("%s exceeds the declared maximum", path)
	}
	return nil
}

func schemaEnumContains(values []any, target any) bool {
	for _, value := range values {
		if schemaJSONEqual(value, target) {
			return true
		}
	}
	return false
}

func schemaJSONEqual(left, right any) bool {
	leftJSON, leftErr := json.Marshal(left)
	rightJSON, rightErr := json.Marshal(right)
	if leftErr != nil || rightErr != nil {
		return false
	}
	return bytes.Equal(leftJSON, rightJSON)
}
