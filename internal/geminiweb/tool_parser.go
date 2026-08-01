package geminiweb

import (
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"strings"

	"gemini-web-runtime/internal/domain"
)

const (
	toolEnvelopeOpenPrefix = `<GWR_TOOL_CALLS`
	toolEnvelopeClose      = `</GWR_TOOL_CALLS>`
)

// ToolParseResult contains only canonical text that was outside a strict tool
// envelope and fully validated calls. It never retains the raw model envelope.
type ToolParseResult struct {
	Text  string
	Calls []domain.ToolCall
}

// ToolEnvelopeParser incrementally filters real upstream text deltas. It may
// retain only a small candidate prefix or bounded envelope until a closing
// marker arrives; it never buffers a full Gemini Web response to simulate
// streaming.
type ToolEnvelopeParser struct {
	plan          *ToolRequestPlan
	pending       string
	inEnvelope    bool
	callCount     int
	envelopesSeen int
	envelopeBytes int
}

func NewToolEnvelopeParser(plan *ToolRequestPlan) *ToolEnvelopeParser {
	return &ToolEnvelopeParser{plan: plan}
}

func (p *ToolEnvelopeParser) Push(delta string) (ToolParseResult, error) {
	if p == nil || p.plan == nil || !p.plan.Enabled() {
		return ToolParseResult{Text: delta}, nil
	}
	p.pending += delta
	result := ToolParseResult{}
	for {
		if !p.inEnvelope {
			index := strings.Index(p.pending, toolEnvelopeOpenPrefix)
			if index < 0 {
				hold := suffixThatMayStartEnvelope(p.pending)
				if hold == 0 {
					result.Text += p.pending
					p.pending = ""
				} else {
					result.Text += p.pending[:len(p.pending)-hold]
					p.pending = p.pending[len(p.pending)-hold:]
				}
				return result, nil
			}
			result.Text += p.pending[:index]
			p.pending = p.pending[index:]
			tagEnd := strings.IndexByte(p.pending, '>')
			if tagEnd < 0 {
				if len(p.pending) > p.plan.config.maxEnvelopeBytes {
					return ToolParseResult{}, toolParseError(toolFailureEnvelopeInvalid)
				}
				return result, nil
			}
			if err := p.validateOpeningTag(p.pending[:tagEnd+1]); err != nil {
				return ToolParseResult{}, err
			}
			if tagEnd+1 > p.plan.config.maxEnvelopeBytes {
				return ToolParseResult{}, toolParseError(toolFailureEnvelopeInvalid)
			}
			if p.envelopesSeen != 0 {
				return ToolParseResult{}, toolParseError(toolFailureEnvelopeInvalid)
			}
			p.envelopesSeen++
			p.envelopeBytes = tagEnd + 1
			p.pending = p.pending[tagEnd+1:]
			p.inEnvelope = true
			continue
		}

		closeIndex := strings.Index(p.pending, toolEnvelopeClose)
		if closeIndex < 0 {
			if p.envelopeBytes+len(p.pending) > p.plan.config.maxEnvelopeBytes {
				return ToolParseResult{}, toolParseError(toolFailureEnvelopeInvalid)
			}
			return result, nil
		}
		if p.envelopeBytes+closeIndex+len(toolEnvelopeClose) > p.plan.config.maxEnvelopeBytes {
			return ToolParseResult{}, toolParseError(toolFailureEnvelopeInvalid)
		}
		calls, err := p.parsePayload(p.pending[:closeIndex])
		if err != nil {
			return ToolParseResult{}, err
		}
		result.Calls = append(result.Calls, calls...)
		p.pending = p.pending[closeIndex+len(toolEnvelopeClose):]
		p.inEnvelope = false
		p.envelopeBytes = 0
	}
}

func (p *ToolEnvelopeParser) Close() (ToolParseResult, error) {
	if p == nil || p.plan == nil || !p.plan.Enabled() {
		return ToolParseResult{}, nil
	}
	if p.inEnvelope {
		return ToolParseResult{}, toolParseError(toolFailureEnvelopeInvalid)
	}
	result := ToolParseResult{Text: p.pending}
	p.pending = ""
	return result, nil
}

func (p *ToolEnvelopeParser) validateOpeningTag(tag string) error {
	const prefix = `<GWR_TOOL_CALLS nonce="`
	const suffix = `">`
	if !strings.HasPrefix(tag, prefix) || !strings.HasSuffix(tag, suffix) {
		return toolParseError(toolFailureEnvelopeInvalid)
	}
	nonce := strings.TrimSuffix(strings.TrimPrefix(tag, prefix), suffix)
	if nonce != p.plan.nonceValue() {
		return toolParseError(toolFailureNonceMismatch)
	}
	return nil
}

func (p *ToolEnvelopeParser) parsePayload(payload string) ([]domain.ToolCall, error) {
	if len(payload) == 0 || len(payload) > p.plan.config.maxEnvelopeBytes {
		return nil, toolParseError(toolFailureEnvelopeInvalid)
	}
	decoder := json.NewDecoder(strings.NewReader(payload))
	decoder.UseNumber()
	var root map[string]json.RawMessage
	if err := decoder.Decode(&root); err != nil {
		return nil, toolParseError(toolFailureEnvelopeInvalid)
	}
	var extra any
	if err := decoder.Decode(&extra); err == nil {
		return nil, toolParseError(toolFailureEnvelopeInvalid)
	} else if err != io.EOF {
		return nil, toolParseError(toolFailureEnvelopeInvalid)
	}
	if len(root) != 1 {
		return nil, toolParseError(toolFailureEnvelopeInvalid)
	}
	rawCalls, found := root["calls"]
	if !found {
		return nil, toolParseError(toolFailureEnvelopeInvalid)
	}
	var calls []json.RawMessage
	if err := json.Unmarshal(rawCalls, &calls); err != nil || len(calls) == 0 {
		return nil, toolParseError(toolFailureEnvelopeInvalid)
	}
	if len(calls)+p.callCount > p.plan.config.maxCalls {
		return nil, toolParseError(toolFailureEnvelopeInvalid)
	}
	argumentsValidator := ToolArgumentsValidator{plan: p.plan}
	parsed := make([]domain.ToolCall, 0, len(calls))
	seenIDs := make(map[string]struct{}, len(calls))
	for index, rawCall := range calls {
		call, err := p.parseCall(rawCall, argumentsValidator, p.callCount+index+1)
		if err != nil {
			return nil, err
		}
		if _, found := seenIDs[call.ID]; found {
			return nil, toolParseError(toolFailureEnvelopeInvalid)
		}
		seenIDs[call.ID] = struct{}{}
		parsed = append(parsed, call)
	}
	p.callCount += len(parsed)
	return parsed, nil
}

func (p *ToolEnvelopeParser) parseCall(raw json.RawMessage, validator ToolArgumentsValidator, ordinal int) (domain.ToolCall, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return domain.ToolCall{}, toolParseError(toolFailureEnvelopeInvalid)
	}
	if len(fields) != 2 {
		return domain.ToolCall{}, toolParseError(toolFailureEnvelopeInvalid)
	}
	rawName, hasName := fields["name"]
	rawArguments, hasArguments := fields["arguments"]
	if !hasName || !hasArguments {
		return domain.ToolCall{}, toolParseError(toolFailureEnvelopeInvalid)
	}
	var name string
	if err := json.Unmarshal(rawName, &name); err != nil || name == "" {
		return domain.ToolCall{}, toolParseError(toolFailureEnvelopeInvalid)
	}
	if _, found := p.plan.declaration(name); !found {
		return domain.ToolCall{}, toolParseError(toolFailureNotAllowed)
	}
	arguments, err := validator.Validate(name, rawArguments)
	if err != nil {
		return domain.ToolCall{}, err
	}
	return domain.ToolCall{
		ID:        "gwr_" + p.plan.nonceValue()[:16] + "_" + strconv.Itoa(ordinal),
		Name:      name,
		Arguments: arguments,
	}, nil
}

func suffixThatMayStartEnvelope(value string) int {
	max := len(value)
	if max > len(toolEnvelopeOpenPrefix)-1 {
		max = len(toolEnvelopeOpenPrefix) - 1
	}
	for length := max; length > 0; length-- {
		if strings.HasPrefix(toolEnvelopeOpenPrefix, value[len(value)-length:]) {
			return length
		}
	}
	return 0
}

// ParseToolOutput applies the same parser used for streamed deltas to a
// completed reverse response. It keeps non-stream and stream validation rules
// identical without calling a non-stream path from streaming code.
func ParseToolOutput(plan *ToolRequestPlan, text string) (ToolParseResult, error) {
	parser := NewToolEnvelopeParser(plan)
	first, err := parser.Push(text)
	if err != nil {
		return ToolParseResult{}, err
	}
	last, err := parser.Close()
	if err != nil {
		return ToolParseResult{}, err
	}
	first.Text += last.Text
	first.Calls = append(first.Calls, last.Calls...)
	return first, nil
}

// ToolFailureMetadata exposes a stable, secret-free diagnostic classification
// for the existing canonical event metadata field. The error-code taxonomy is
// intentionally unchanged by CP-001.
func ToolFailureMetadata(err error) map[string]any {
	var toolErr *ToolEmulationError
	if !errors.As(err, &toolErr) || toolErr.Reason == "" {
		return nil
	}
	return map[string]any{"tool_error_reason": toolErr.Reason}
}
