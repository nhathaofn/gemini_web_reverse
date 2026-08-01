package geminiweb

import (
	"bytes"
	"encoding/json"
	"strings"

	"gemini-web-runtime/internal/domain"
	"gemini-web-runtime/internal/geminiweb/protocol"
)

// ResponseDecodeError intentionally carries no raw response fragment. Its
// code is sufficient for health/cooldown and canonical error mapping without
// risking private upstream content in logs or API responses.
type ResponseDecodeError struct {
	Code   domain.ErrorCode
	Reason string
}

func (e *ResponseDecodeError) Error() string {
	if e == nil {
		return "Gemini Web response decode failed"
	}
	return "Gemini Web response decode failed: " + string(e.Code)
}

func responseDecodeError(code domain.ErrorCode, reason string) error {
	return &ResponseDecodeError{Code: code, Reason: reason}
}

// DecodedGenerateResponse is private-protocol output before canonical mapping.
// It retains only sanitized text, continuation identifiers, and structured
// generated-media metadata required by the later media and stream phases.
// ResponseID and FinishReason intentionally remain empty unless a future
// reviewed protocol profile proves their upstream source; this decoder does
// not use nearby payload positions or transport completion as substitutes.
type DecodedGenerateResponse struct {
	Text           string
	Thought        string
	Candidates     []DecodedCandidate
	ConversationID string
	ResponseID     string
	ChoiceID       string
	Media          []GeneratedMediaMetadata
	FinishReason   string
}

type DecodedCandidate struct {
	ChoiceID string
	Text     string
	Thought  string
	Media    []GeneratedMediaMetadata
}

// GeneratedMediaMetadata is deliberately not a canonical Media value yet.
// Phase 7 validates the URL host, redirects, content type, bytes, and size
// before an item can become a canonical response/event media payload.
type GeneratedMediaMetadata struct {
	URI       string
	Name      string
	MIMEType  string
	Width     int64
	Height    int64
	SizeBytes int64
}

// DecodeGenerateResponse decodes the complete body returned by the fixed
// Gemini Web generate RPC. Upstream still uses record framing even for this
// non-stream endpoint; later Phase 6 consumes the same record semantics from
// bytes as they arrive. No response is manufactured if the private shape
// differs from the reviewed profile.
func DecodeGenerateResponse(body []byte) (DecodedGenerateResponse, error) {
	if len(bytes.TrimSpace(body)) == 0 {
		return DecodedGenerateResponse{}, responseDecodeError(domain.ErrorUpstreamProtocolChanged, "empty response")
	}
	var latest DecodedGenerateResponse
	foundCandidate := false
	foundRecord := false
	for _, rawLine := range bytes.Split(body, []byte{'\n'}) {
		line := bytes.TrimSpace(rawLine)
		if len(line) == 0 {
			continue
		}
		line = bytes.TrimSpace(bytes.TrimPrefix(line, []byte(protocol.AntiXSSIPrefixV1)))
		if len(line) == 0 || isRecordLengthLine(line) {
			continue
		}
		records, err := decodeResponseRecordLine(line)
		if err != nil {
			return DecodedGenerateResponse{}, err
		}
		for _, record := range records {
			if containsBardErrorInfo(record) {
				return DecodedGenerateResponse{}, responseDecodeError(domain.ErrorUpstreamForbidden, "Gemini Web returned BardErrorInfo")
			}
			if !isWRBFRRecord(record) {
				continue
			}
			foundRecord = true
			decoded, hasCandidate, err := decodeWRBFRRecord(record)
			if err != nil {
				return DecodedGenerateResponse{}, err
			}
			if hasCandidate {
				latest = decoded
				foundCandidate = true
			}
		}
	}
	if !foundRecord || !foundCandidate {
		return DecodedGenerateResponse{}, responseDecodeError(domain.ErrorUpstreamProtocolChanged, "no reviewed Gemini Web response candidate")
	}
	return latest, nil
}

func decodeResponseRecordLine(line []byte) ([][]any, error) {
	var root any
	if err := json.Unmarshal(line, &root); err != nil {
		return nil, responseDecodeError(domain.ErrorUpstreamProtocolChanged, "invalid record JSON")
	}
	if containsBardErrorInfo(root) {
		return nil, responseDecodeError(domain.ErrorUpstreamForbidden, "Gemini Web returned BardErrorInfo")
	}
	values, ok := root.([]any)
	if !ok {
		return nil, responseDecodeError(domain.ErrorUpstreamProtocolChanged, "record root is not an array")
	}
	if isWRBFRRecord(values) {
		return [][]any{values}, nil
	}
	records := make([][]any, 0, len(values))
	for _, value := range values {
		record, ok := value.([]any)
		if !ok {
			return nil, responseDecodeError(domain.ErrorUpstreamProtocolChanged, "record entry is not an array")
		}
		records = append(records, record)
	}
	return records, nil
}

func isWRBFRRecord(record []any) bool {
	if len(record) <= protocol.V1RecordNameIndex {
		return false
	}
	name, ok := record[protocol.V1RecordNameIndex].(string)
	return ok && name == protocol.V1RecordNameWRBFR
}

func decodeWRBFRRecord(record []any) (DecodedGenerateResponse, bool, error) {
	if len(record) <= protocol.V1RecordPayloadIndex {
		return DecodedGenerateResponse{}, false, responseDecodeError(domain.ErrorUpstreamProtocolChanged, "wrb.fr record is incomplete")
	}
	payloadString, ok := record[protocol.V1RecordPayloadIndex].(string)
	if !ok || payloadString == "" {
		return DecodedGenerateResponse{}, false, responseDecodeError(domain.ErrorUpstreamProtocolChanged, "wrb.fr payload is malformed")
	}
	var payload []any
	if err := json.Unmarshal([]byte(payloadString), &payload); err != nil {
		return DecodedGenerateResponse{}, false, responseDecodeError(domain.ErrorUpstreamProtocolChanged, "wrb.fr inner payload is malformed")
	}
	if containsBardErrorInfo(payload) {
		return DecodedGenerateResponse{}, false, responseDecodeError(domain.ErrorUpstreamForbidden, "Gemini Web returned BardErrorInfo")
	}
	if len(payload) <= protocol.V1ResponseCandidatesIndex || payload[protocol.V1ResponseCandidatesIndex] == nil {
		return DecodedGenerateResponse{}, false, nil
	}
	candidateValues, ok := payload[protocol.V1ResponseCandidatesIndex].([]any)
	if !ok || len(candidateValues) == 0 {
		return DecodedGenerateResponse{}, false, responseDecodeError(domain.ErrorUpstreamProtocolChanged, "wrb.fr candidates are malformed")
	}

	decoded := DecodedGenerateResponse{}
	if len(payload) > protocol.V1ResponseConversationIDIndex && payload[protocol.V1ResponseConversationIDIndex] != nil {
		conversationID, ok := payload[protocol.V1ResponseConversationIDIndex].(string)
		if !ok {
			return DecodedGenerateResponse{}, false, responseDecodeError(domain.ErrorUpstreamProtocolChanged, "conversation ID is malformed")
		}
		decoded.ConversationID = conversationID
	}
	decoded.Candidates = make([]DecodedCandidate, 0, len(candidateValues))
	for _, rawCandidate := range candidateValues {
		candidateValues, ok := rawCandidate.([]any)
		if !ok {
			return DecodedGenerateResponse{}, false, responseDecodeError(domain.ErrorUpstreamProtocolChanged, "candidate is malformed")
		}
		candidate, err := decodeCandidate(candidateValues)
		if err != nil {
			return DecodedGenerateResponse{}, false, err
		}
		decoded.Candidates = append(decoded.Candidates, candidate)
	}
	chosen := decoded.Candidates[0]
	decoded.Text = chosen.Text
	decoded.Thought = chosen.Thought
	decoded.ChoiceID = chosen.ChoiceID
	decoded.Media = append([]GeneratedMediaMetadata(nil), chosen.Media...)
	return decoded, true, nil
}

func decodeCandidate(candidate []any) (DecodedCandidate, error) {
	decoded := DecodedCandidate{}
	if len(candidate) > protocol.V1CandidateChoiceIDIndex && candidate[protocol.V1CandidateChoiceIDIndex] != nil {
		choiceID, ok := candidate[protocol.V1CandidateChoiceIDIndex].(string)
		if !ok {
			return DecodedCandidate{}, responseDecodeError(domain.ErrorUpstreamProtocolChanged, "candidate choice ID is malformed")
		}
		decoded.ChoiceID = choiceID
	}
	if len(candidate) > protocol.V1CandidateContentPartsIndex && candidate[protocol.V1CandidateContentPartsIndex] != nil {
		contentParts, ok := candidate[protocol.V1CandidateContentPartsIndex].([]any)
		if !ok || len(contentParts) <= protocol.V1CandidateContentTextIndex {
			return DecodedCandidate{}, responseDecodeError(domain.ErrorUpstreamProtocolChanged, "candidate content is malformed")
		}
		if contentParts[protocol.V1CandidateContentTextIndex] != nil {
			rawText, ok := contentParts[protocol.V1CandidateContentTextIndex].(string)
			if !ok {
				return DecodedCandidate{}, responseDecodeError(domain.ErrorUpstreamProtocolChanged, "candidate text is malformed")
			}
			decoded.Thought, decoded.Text = splitThoughtAndText(rawText)
		}
	}
	media, err := decodeGeneratedMedia(candidate)
	if err != nil {
		return DecodedCandidate{}, err
	}
	decoded.Media = media
	return decoded, nil
}

func decodeGeneratedMedia(candidate []any) ([]GeneratedMediaMetadata, error) {
	if len(candidate) <= protocol.V1CandidateGeneratedMediaIndex || candidate[protocol.V1CandidateGeneratedMediaIndex] == nil {
		return nil, nil
	}
	mediaSlot, ok := candidate[protocol.V1CandidateGeneratedMediaIndex].([]any)
	if !ok || len(mediaSlot) <= protocol.V1GeneratedMediaGroupIndex || mediaSlot[protocol.V1GeneratedMediaGroupIndex] == nil {
		return nil, responseDecodeError(domain.ErrorUpstreamProtocolChanged, "generated media slot is malformed")
	}
	mediaGroups, ok := mediaSlot[protocol.V1GeneratedMediaGroupIndex].([]any)
	if !ok || len(mediaGroups) <= protocol.V1GeneratedMediaFirstGroupIndex || mediaGroups[protocol.V1GeneratedMediaFirstGroupIndex] == nil {
		return nil, responseDecodeError(domain.ErrorUpstreamProtocolChanged, "generated media group is malformed")
	}
	generatedValues, ok := mediaGroups[protocol.V1GeneratedMediaFirstGroupIndex].([]any)
	if !ok {
		return nil, responseDecodeError(domain.ErrorUpstreamProtocolChanged, "generated media entries are malformed")
	}
	media := make([]GeneratedMediaMetadata, 0, len(generatedValues))
	seenURIs := make(map[string]struct{}, len(generatedValues))
	for _, rawGenerated := range generatedValues {
		generated, ok := rawGenerated.([]any)
		if !ok || len(generated) <= protocol.V1GeneratedMediaNodeWrapperIndex || generated[protocol.V1GeneratedMediaNodeWrapperIndex] == nil {
			return nil, responseDecodeError(domain.ErrorUpstreamProtocolChanged, "generated media node is malformed")
		}
		wrapper, ok := generated[protocol.V1GeneratedMediaNodeWrapperIndex].([]any)
		if !ok || len(wrapper) <= protocol.V1GeneratedMediaMetadataIndex || wrapper[protocol.V1GeneratedMediaMetadataIndex] == nil {
			return nil, responseDecodeError(domain.ErrorUpstreamProtocolChanged, "generated media wrapper is malformed")
		}
		metadata, ok := wrapper[protocol.V1GeneratedMediaMetadataIndex].([]any)
		if !ok || len(metadata) <= protocol.V1GeneratedMediaMIMETypeIndex {
			return nil, responseDecodeError(domain.ErrorUpstreamProtocolChanged, "generated media metadata is malformed")
		}
		item, err := decodeGeneratedMediaMetadata(metadata)
		if err != nil {
			return nil, err
		}
		if _, found := seenURIs[item.URI]; found {
			continue
		}
		seenURIs[item.URI] = struct{}{}
		media = append(media, item)
	}
	return media, nil
}

func decodeGeneratedMediaMetadata(metadata []any) (GeneratedMediaMetadata, error) {
	uri, ok := stringAt(metadata, protocol.V1GeneratedMediaURLIndex)
	if !ok || uri == "" {
		return GeneratedMediaMetadata{}, responseDecodeError(domain.ErrorUpstreamProtocolChanged, "generated media URL is malformed")
	}
	mimeType, ok := stringAt(metadata, protocol.V1GeneratedMediaMIMETypeIndex)
	if !ok || !strings.HasPrefix(strings.ToLower(mimeType), "image/") {
		return GeneratedMediaMetadata{}, responseDecodeError(domain.ErrorUpstreamProtocolChanged, "generated media MIME type is malformed")
	}
	item := GeneratedMediaMetadata{URI: uri, MIMEType: mimeType}
	if name, found := stringAt(metadata, protocol.V1GeneratedMediaFilenameIndex); found {
		item.Name = name
	}
	if len(metadata) > protocol.V1GeneratedMediaDimensionsIndex && metadata[protocol.V1GeneratedMediaDimensionsIndex] != nil {
		dimensions, ok := metadata[protocol.V1GeneratedMediaDimensionsIndex].([]any)
		if !ok {
			return GeneratedMediaMetadata{}, responseDecodeError(domain.ErrorUpstreamProtocolChanged, "generated media dimensions are malformed")
		}
		if width, found := integerAt(dimensions, protocol.V1GeneratedMediaWidthIndex); found {
			item.Width = width
		}
		if height, found := integerAt(dimensions, protocol.V1GeneratedMediaHeightIndex); found {
			item.Height = height
		}
		if sizeBytes, found := integerAt(dimensions, protocol.V1GeneratedMediaSizeBytesIndex); found {
			item.SizeBytes = sizeBytes
		}
	}
	return item, nil
}

func splitThoughtAndText(raw string) (string, string) {
	startMarkers := []string{protocol.ThoughtStartV1, protocol.ThoughtStartAltV1}
	startIndex := -1
	startLength := 0
	for _, marker := range startMarkers {
		if index := strings.Index(raw, marker); index >= 0 {
			startIndex = index
			startLength = len(marker)
			break
		}
	}
	if startIndex < 0 {
		return "", raw
	}
	endIndex := strings.Index(raw[startIndex+startLength:], protocol.ThoughtEndV1)
	if endIndex < 0 {
		return strings.TrimSpace(raw[startIndex+startLength:]), strings.TrimSpace(raw[:startIndex])
	}
	endIndex += startIndex + startLength
	thought := strings.TrimSpace(raw[startIndex+startLength : endIndex])
	text := strings.TrimSpace(raw[:startIndex] + raw[endIndex+len(protocol.ThoughtEndV1):])
	return thought, text
}

func containsBardErrorInfo(value any) bool {
	switch typed := value.(type) {
	case []any:
		for _, child := range typed {
			if containsBardErrorInfo(child) {
				return true
			}
		}
	case map[string]any:
		for _, child := range typed {
			if containsBardErrorInfo(child) {
				return true
			}
		}
	case string:
		return strings.Contains(typed, protocol.BardErrorMarkerV1)
	}
	return false
}

func isRecordLengthLine(value []byte) bool {
	if len(value) == 0 {
		return false
	}
	for _, character := range value {
		if character < '0' || character > '9' {
			return false
		}
	}
	return true
}

func stringAt(values []any, index int) (string, bool) {
	if len(values) <= index || values[index] == nil {
		return "", false
	}
	value, ok := values[index].(string)
	return value, ok
}

func integerAt(values []any, index int) (int64, bool) {
	if len(values) <= index || values[index] == nil {
		return 0, false
	}
	value, ok := values[index].(float64)
	if !ok || value < 0 || value != float64(int64(value)) {
		return 0, false
	}
	return int64(value), true
}
