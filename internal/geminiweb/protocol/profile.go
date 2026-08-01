package protocol

import (
	"encoding/json"
	"fmt"
)

// ProtocolProfile is the fixed private-protocol boundary. It is intentionally
// not a provider abstraction or a registry: production always uses Current.
// The interface exists to make a profile-version regression testable.
type ProtocolProfile interface {
	Name() string
	FixtureVersion() string
	BootstrapFields() BootstrapFields
	GenerateRPC() RPCSpec
	NewGeneratePayloadTemplate() []any
	NewTextMessageContent(text string) ([]any, error)
	NewMessageContent(text string, attachments []AttachmentReference) ([]any, error)
	NewConversationMetadata(metadata ConversationMetadata) []any
	EncodeGenerateEnvelope(serializedPayload string) ([]byte, error)
	DecodeBootstrap([]byte) (BootstrapData, error)
	Validate() error
}

// AttachmentReference is the sanitized private attachment tuple accepted by
// the reviewed profile. It is intentionally smaller than domain.FileRef: MIME
// and bytes were validated/materialized before this protocol boundary.
type AttachmentReference struct {
	ID   string
	Name string
}

// ConversationMetadata contains only the three upstream continuation values
// that profile v1 has an observed payload representation for. Account/model
// validation remains in geminiweb because those are canonical invariants, not
// private protocol positions.
type ConversationMetadata struct {
	ConversationID string
	ResponseID     string
	ChoiceID       string
}

// BootstrapFields declares the only private bootstrap names used by a profile.
// Their values are field identifiers, never discovered secret values.
type BootstrapFields struct {
	XSRF       string
	BuildLabel string
	SessionID  string
	PushID     string
	Language   string
}

// RPCSpec groups the complete static v1 request framing. Dynamic fields such
// as build label, session ID, XSRF, language, and model stay out of this type
// and must come from the active account/session/request.
type RPCSpec struct {
	Path              string
	FormRequestField  string
	FormXSRFField     string
	QueryBuildLabel   string
	QueryLanguage     string
	QueryRequestID    string
	QueryResponseType string
	QuerySessionID    string
	QueryXSRF         string
	ChunkResponseType string
}

type profileV1 struct{}

func (profileV1) Name() string { return ProfileNameV1 }

func (profileV1) FixtureVersion() string { return FixtureVersionV1 }

func (profileV1) BootstrapFields() BootstrapFields {
	return BootstrapFields{
		XSRF:       BootstrapFieldXSRFV1,
		BuildLabel: BootstrapFieldBuildLabelV1,
		SessionID:  BootstrapFieldSessionIDV1,
		PushID:     BootstrapFieldPushIDV1,
		Language:   BootstrapFieldLanguageV1,
	}
}

func (profileV1) GenerateRPC() RPCSpec {
	return RPCSpec{
		Path:              GenerateRPCPathV1,
		FormRequestField:  FormRequestV1,
		FormXSRFField:     FormXSRFV1,
		QueryBuildLabel:   QueryBuildLabelV1,
		QueryLanguage:     QueryLanguageV1,
		QueryRequestID:    QueryRequestIDV1,
		QueryResponseType: QueryResponseTypeV1,
		QuerySessionID:    QuerySessionIDV1,
		QueryXSRF:         QueryXSRFV1,
		ChunkResponseType: ResponseTypeChunkV1,
	}
}

// NewGeneratePayloadTemplate returns a fresh v1 private-payload shell. Its
// dynamic slots remain unset until the canonical request builder supplies
// discovered/request-specific values. In particular it never injects a model,
// build label, session value, or a fallback/default model.
func (profileV1) NewGeneratePayloadTemplate() []any {
	payload := make([]any, V1GeneratePayloadLength)
	payload[V1GenerateFieldLanguage] = []any{""}
	payload[V1GenerateFieldConversationMetadata] = profileV1{}.NewConversationMetadata(ConversationMetadata{})
	payload[V1GenerateFieldMode] = []any{v1GenerateModeValue}
	payload[V1GenerateFieldClientMarker] = v1GenerateClientMarkerValue
	payload[V1GenerateFieldResponseMode] = v1GenerateResponseModeValue
	payload[V1GenerateFieldReservedZero] = v1GenerateZeroValue
	payload[V1GenerateFieldReasoning] = []any{[]any{v1GenerateReasoningDefault}}
	payload[V1GenerateFieldReservedRequestZero] = v1GenerateZeroValue
	payload[V1GenerateFieldFeatureMarker] = v1GenerateClientMarkerValue
	payload[V1GenerateFieldResponseFormat] = []any{v1GenerateResponseFormatValue}
	payload[V1GenerateFieldCapabilityMarker] = []any{v1GenerateCapabilityMarkerValue}
	payload[V1GenerateFieldReservedGenerationZero] = v1GenerateZeroValue
	payload[V1GenerateFieldToolEnvelope] = []any{}
	payload[V1GenerateFieldProtocolVersion] = v1GenerateProtocolVersionValue
	return payload
}

// NewTextMessageContent owns the private message-content position for a
// simple text-only request. Attachment/continuation forms are added through
// named v1 fields by the canonical request builder.
func (profileV1) NewTextMessageContent(text string) ([]any, error) {
	return profileV1{}.NewMessageContent(text, nil)
}

// NewMessageContent owns all reviewed v1 message/attachment positions. The
// attachment tuple follows the direct Gemini Web reference form
// [[file-id], file-name]; no caller recreates those positional arrays.
func (profileV1) NewMessageContent(text string, attachments []AttachmentReference) ([]any, error) {
	if text == "" {
		return nil, fmt.Errorf("Gemini Web text message must not be empty")
	}
	if len(attachments) == 0 {
		message := make([]any, V1GenerateMessageText+1)
		message[V1GenerateMessageText] = text
		return message, nil
	}

	message := make([]any, V1GenerateMessageAttachmentMode+1)
	message[V1GenerateMessageText] = text
	message[V1GenerateMessageRoleMarker] = v1GenerateZeroValue
	attachmentList := make([]any, 0, len(attachments))
	for _, attachment := range attachments {
		if attachment.ID == "" {
			return nil, fmt.Errorf("Gemini Web attachment reference must not be empty")
		}
		reference := make([]any, V1GenerateAttachmentReferenceID+1)
		reference[V1GenerateAttachmentReferenceID] = attachment.ID
		attachmentTuple := make([]any, V1GenerateAttachmentName+1)
		attachmentTuple[V1GenerateAttachmentReference] = reference
		attachmentTuple[V1GenerateAttachmentName] = attachment.Name
		attachmentList = append(attachmentList, attachmentTuple)
	}
	message[V1GenerateMessageAttachmentList] = attachmentList
	message[V1GenerateMessageAttachmentMode] = v1GenerateZeroValue
	return message, nil
}

// NewConversationMetadata owns the reviewed continuation positions while
// retaining the v1 default metadata shell when the request starts a new turn.
func (profileV1) NewConversationMetadata(metadata ConversationMetadata) []any {
	values := make([]any, V1ConversationMetadataLength)
	values[V1ConversationID] = metadata.ConversationID
	values[V1ConversationResponseID] = metadata.ResponseID
	values[V1ConversationChoiceID] = metadata.ChoiceID
	values[V1ConversationMetadataLength-1] = ""
	return values
}

// EncodeGenerateEnvelope owns the positional outer private envelope so callers
// never recreate its indexes outside the reviewed profile.
func (profileV1) EncodeGenerateEnvelope(serializedPayload string) ([]byte, error) {
	if serializedPayload == "" {
		return nil, fmt.Errorf("Gemini Web protocol payload must not be empty")
	}
	envelope := make([]any, V1OuterEnvelopeSerializedPayloadIndex+1)
	envelope[V1OuterEnvelopeMetadataIndex] = nil
	envelope[V1OuterEnvelopeSerializedPayloadIndex] = serializedPayload
	return json.Marshal(envelope)
}

func (profileV1) DecodeBootstrap(body []byte) (BootstrapData, error) {
	return decodeBootstrapWithFields(body, profileV1{}.BootstrapFields())
}

func (profileV1) Validate() error {
	if ProfileNameV1 == "" || FixtureVersionV1 == "" || GenerateRPCPathV1 == "" {
		return fmt.Errorf("Gemini Web protocol profile v1 has missing identity or RPC path")
	}
	fields := profileV1{}.BootstrapFields()
	if fields.XSRF == "" || fields.BuildLabel == "" || fields.SessionID == "" || fields.PushID == "" || fields.Language == "" {
		return fmt.Errorf("Gemini Web protocol profile v1 has missing bootstrap field")
	}
	if V1OuterEnvelopeSerializedPayloadIndex >= 2 || V1GeneratePayloadLength <= V1GenerateFieldProtocolVersion || V1ConversationMetadataLength <= V1ConversationChoiceID {
		return fmt.Errorf("Gemini Web protocol profile v1 has invalid payload layout")
	}
	return nil
}
