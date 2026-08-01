package domain

type EventType string

const (
	EventResponseStarted     EventType = "response.started"
	EventModelResolved       EventType = "model.resolved"
	EventTextDelta           EventType = "text.delta"
	EventThoughtDelta        EventType = "thought.delta"
	EventToolCallDetected    EventType = "tool_call.detected"
	EventMediaGenerated      EventType = "media.generated"
	EventConversationUpdated EventType = "conversation.updated"
	EventUsageUpdated        EventType = "usage.updated"
	EventResponseCompleted   EventType = "response.completed"
	EventResponseFailed      EventType = "response.failed"
)

// Event is the canonical streaming item. Its JSON form is intentionally
// independent from the Gemini Web private protocol.
type Event struct {
	Sequence     int64              `json:"sequence"`
	RequestID    string             `json:"request_id"`
	Engine       Engine             `json:"engine"`
	Type         EventType          `json:"type"`
	TextDelta    string             `json:"delta,omitempty"`
	ThoughtDelta string             `json:"thought_delta,omitempty"`
	ToolCall     *ToolCall          `json:"tool_call,omitempty"`
	Media        *Media             `json:"media,omitempty"`
	Usage        *Usage             `json:"usage,omitempty"`
	Model        *ResolvedModel     `json:"model,omitempty"`
	Conversation *ConversationState `json:"conversation,omitempty"`
	Error        *RuntimeError      `json:"error,omitempty"`
	// FinishReason is optional upstream metadata. Terminality is determined by
	// Type, so an unavailable upstream reason is omitted rather than guessed.
	FinishReason string         `json:"finish_reason,omitempty"`
	Metadata     map[string]any `json:"metadata,omitempty"`
}

func NewEvent(sequence int64, requestID string, eventType EventType) Event {
	return Event{
		Sequence:  sequence,
		RequestID: requestID,
		Engine:    EngineGeminiWebReverse,
		Type:      eventType,
	}
}

func (e Event) Validate() error {
	if e.Sequence <= 0 {
		return invalidRequest("event.sequence", "must be positive")
	}
	if e.RequestID == "" {
		return invalidRequest("event.request_id", "is required")
	}
	if e.Engine != EngineGeminiWebReverse {
		return invalidRequest("event.engine", "must be gemini_web_reverse")
	}
	switch e.Type {
	case EventResponseStarted:
		return nil
	case EventModelResolved:
		if e.Model == nil {
			return invalidRequest("event.model", "is required for model.resolved")
		}
		return e.Model.Validate("event.model")
	case EventTextDelta:
		if e.TextDelta == "" {
			return invalidRequest("event.delta", "is required for text.delta")
		}
	case EventThoughtDelta:
		if e.ThoughtDelta == "" {
			return invalidRequest("event.thought_delta", "is required for thought.delta")
		}
	case EventToolCallDetected:
		if e.ToolCall == nil || e.ToolCall.Name == "" {
			return invalidRequest("event.tool_call", "is required for tool_call.detected")
		}
	case EventMediaGenerated:
		if e.Media == nil || e.Media.MIMEType == "" || e.Media.Source == "" {
			return invalidRequest("event.media", "mime_type and source are required for media.generated")
		}
	case EventConversationUpdated:
		if e.Conversation == nil {
			return invalidRequest("event.conversation", "is required for conversation.updated")
		}
		return e.Conversation.Validate("event.conversation")
	case EventUsageUpdated:
		if e.Usage == nil {
			return invalidRequest("event.usage", "is required for usage.updated")
		}
	case EventResponseCompleted:
		if e.Error != nil {
			return invalidRequest("event.error", "must be absent for response.completed")
		}
	case EventResponseFailed:
		if e.Error == nil {
			return invalidRequest("event.error", "is required for response.failed")
		}
		if e.Error.RequestID != "" && e.Error.RequestID != e.RequestID {
			return invalidRequest("event.error.request_id", "must match event.request_id")
		}
		return e.Error.Validate()
	default:
		return invalidRequest("event.type", "unknown event type")
	}
	return nil
}

// EventStreamValidator enforces the API lifecycle invariants for a single
// request. RequireModelResolved is set by the future dynamic resolver.
type EventStreamValidator struct {
	requireModelResolved bool
	started              bool
	modelResolved        bool
	outputEmitted        bool
	terminal             bool
	lastSequence         int64
	requestID            string
}

func NewEventStreamValidator(requireModelResolved bool) *EventStreamValidator {
	return &EventStreamValidator{requireModelResolved: requireModelResolved}
}

func (v *EventStreamValidator) Consume(event Event) error {
	if err := event.Validate(); err != nil {
		return err
	}
	if event.Sequence <= v.lastSequence {
		return invalidRequest("event.sequence", "must increase monotonically")
	}
	if !v.started {
		if event.Type != EventResponseStarted {
			return invalidRequest("event.type", "first event must be response.started")
		}
		v.started = true
		v.requestID = event.RequestID
		v.lastSequence = event.Sequence
		return nil
	}
	if event.RequestID != v.requestID {
		return invalidRequest("event.request_id", "must match the stream request_id")
	}
	if v.terminal {
		return invalidRequest("event.type", "event emitted after terminal event")
	}
	if event.Type == EventResponseStarted {
		return invalidRequest("event.type", "response.started may occur only once")
	}
	if (event.Type == EventTextDelta || event.Type == EventThoughtDelta || event.Type == EventToolCallDetected) &&
		v.requireModelResolved && !v.modelResolved {
		return invalidRequest("event.type", "model.resolved must precede text, thought, or tool output")
	}
	if event.Type == EventTextDelta || event.Type == EventThoughtDelta || event.Type == EventToolCallDetected {
		v.outputEmitted = true
	}
	if event.Type == EventModelResolved {
		if v.modelResolved {
			return invalidRequest("event.type", "model.resolved may occur only once")
		}
		if v.outputEmitted {
			return invalidRequest("event.type", "model.resolved must precede text, thought, or tool output")
		}
		v.modelResolved = true
	}
	if isTerminalEvent(event.Type) {
		v.terminal = true
	}
	v.lastSequence = event.Sequence
	return nil
}

func (v *EventStreamValidator) Finalize() error {
	if !v.started {
		return invalidRequest("event", "stream is missing response.started")
	}
	if !v.terminal {
		return invalidRequest("event", "stream is missing a terminal event")
	}
	return nil
}

func ValidateEventLifecycle(events []Event, requireModelResolved bool) error {
	validator := NewEventStreamValidator(requireModelResolved)
	for _, event := range events {
		if err := validator.Consume(event); err != nil {
			return err
		}
	}
	return validator.Finalize()
}

func isTerminalEvent(eventType EventType) bool {
	return eventType == EventResponseCompleted || eventType == EventResponseFailed
}
