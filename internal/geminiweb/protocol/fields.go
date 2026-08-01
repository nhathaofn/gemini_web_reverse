package protocol

// v1 private-protocol facts are deliberately declared in one file. They are
// not API contract fields and must not be copied into canonical DTO packages.
// A new fact requires a sanitized fixture and a profile-version review.
const (
	ProfileNameV1       = "gemini_web_reverse_v1"
	FixtureVersionV1    = "gemini-web-reverse-v1-fixtures"
	GenerateRPCPathV1   = "/_/BardChatUi/data/assistant.lamda.BardFrontendService/StreamGenerate"
	BootstrapAppPathV1  = "/app"
	CookieRotatePathV1  = "/RotateCookies"
	QueryBuildLabelV1   = "bl"
	QueryLanguageV1     = "hl"
	QueryRequestIDV1    = "_reqid"
	QueryResponseTypeV1 = "rt"
	QuerySessionIDV1    = "f.sid"
	QueryXSRFV1         = "at"
	FormRequestV1       = "f.req"
	FormXSRFV1          = "at"
	ResponseTypeChunkV1 = "c"
	AntiXSSIPrefixV1    = ")]}'"
	BardErrorMarkerV1   = "BardErrorInfo"
	ThoughtStartV1      = "<ctrl94>thought"
	ThoughtStartAltV1   = "<ctrl94>"
	ThoughtEndV1        = "<ctrl95>"
)

// Bootstrap field names are private Gemini Web keys, not values supplied by
// configuration. The parser must fail when required facts are absent instead
// of manufacturing a compatible-looking request.
const (
	BootstrapFieldXSRFV1       = "SNlM0e"
	BootstrapFieldBuildLabelV1 = "cfb2h"
	BootstrapFieldSessionIDV1  = "FdrFJe"
	BootstrapFieldPushIDV1     = "qKIAYe"
	BootstrapFieldLanguageV1   = "TuX5cc"
)

// All v1 payload positions have names here. The values originate from direct
// reverse protocol observations in the referenced implementations and are
// regression-protected by sanitized fixtures. No production code may use an
// unnamed private-payload offset.
const (
	V1OuterEnvelopeMetadataIndex          = 0
	V1OuterEnvelopeSerializedPayloadIndex = 1

	V1GeneratePayloadLength                   = 69
	V1GenerateFieldMessage                    = 0
	V1GenerateFieldLanguage                   = 1
	V1GenerateFieldConversationMetadata       = 2
	V1GenerateFieldModel                      = 3
	V1GenerateFieldMode                       = 6
	V1GenerateFieldClientMarker               = 7
	V1GenerateFieldResponseMode               = 10
	V1GenerateFieldReservedZero               = 11
	V1GenerateFieldReasoning                  = 17
	V1GenerateFieldReservedRequestZero        = 18
	V1GenerateFieldFeatureMarker              = 27
	V1GenerateFieldResponseFormat             = 30
	V1GenerateFieldCapabilityMarker           = 41
	V1GenerateFieldTemporary                  = 45
	V1GenerateFieldReservedGenerationZero     = 53
	V1GenerateFieldRequestID                  = 59
	V1GenerateFieldToolEnvelope               = 61
	V1GenerateFieldTemporaryMode              = 67
	V1GenerateFieldProtocolVersion            = 68
	V1GenerateMessageText                     = 0
	V1GenerateMessageRoleMarker               = 1
	V1GenerateMessageReserved                 = 2
	V1GenerateMessageAttachmentList           = 3
	V1GenerateMessageReservedAfterAttachments = 4
	V1GenerateMessageReservedSecond           = 5
	V1GenerateMessageAttachmentMode           = 6
	V1GenerateAttachmentReference             = 0
	V1GenerateAttachmentName                  = 1
	V1GenerateAttachmentReferenceID           = 0
	V1ConversationID                          = 0
	V1ConversationResponseID                  = 1
	V1ConversationChoiceID                    = 2
	V1ConversationMetadataLength              = 10

	V1RecordNameIndex    = 0
	V1RecordRPCIDIndex   = 1
	V1RecordPayloadIndex = 2
	V1RecordNameWRBFR    = "wrb.fr"

	V1ResponseConversationIDIndex = 1
	V1ResponseCandidatesIndex     = 4
	V1CandidateChoiceIDIndex      = 0
	V1CandidateContentPartsIndex  = 1
	V1CandidateContentTextIndex   = 0

	V1CandidateGeneratedMediaIndex   = 12
	V1GeneratedMediaGroupIndex       = 7
	V1GeneratedMediaFirstGroupIndex  = 0
	V1GeneratedMediaNodeWrapperIndex = 0
	V1GeneratedMediaMetadataIndex    = 3
	V1GeneratedMediaFilenameIndex    = 2
	V1GeneratedMediaURLIndex         = 3
	V1GeneratedMediaMIMETypeIndex    = 5
	V1GeneratedMediaDimensionsIndex  = 6
	V1GeneratedMediaWidthIndex       = 0
	V1GeneratedMediaHeightIndex      = 1
	V1GeneratedMediaSizeBytesIndex   = 2
)

const (
	v1GenerateModeValue             = 1
	v1GenerateClientMarkerValue     = 1
	v1GenerateResponseModeValue     = 1
	v1GenerateResponseFormatValue   = 4
	v1GenerateCapabilityMarkerValue = 1
	v1GenerateProtocolVersionValue  = 2
	v1GenerateTemporaryValue        = 1
	v1GenerateTemporaryModeValue    = 0
	v1GenerateZeroValue             = 0
	v1GenerateReasoningDefault      = 0
)
