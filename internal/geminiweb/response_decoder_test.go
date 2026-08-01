package geminiweb

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"gemini-web-runtime/internal/domain"
	"gemini-web-runtime/internal/geminiweb/protocol"
)

func TestDecodeGenerateResponseParsesReviewedWRBFRFixture(t *testing.T) {
	decoded, err := DecodeGenerateResponse(loadResponseFixture(t, "non_stream_complete.txt"))
	if err != nil {
		t.Fatalf("DecodeGenerateResponse() error = %v", err)
	}
	if decoded.Text != "answer" || decoded.Thought != "reasoning" {
		t.Fatalf("decoded text/thought = %#v", decoded)
	}
	if decoded.ConversationID != "conversation-1" || decoded.ChoiceID != "choice-1" || decoded.ResponseID != "" {
		t.Fatalf("decoded conversation state = %#v", decoded)
	}
	if decoded.FinishReason != "" {
		t.Fatalf("decoded finish reason = %q, want absent from reviewed fixture", decoded.FinishReason)
	}
	if len(decoded.Candidates) != 1 || decoded.Candidates[0].Text != "answer" {
		t.Fatalf("decoded candidates = %#v", decoded.Candidates)
	}
}

func TestDecodeGenerateResponseParsesStructuredGeneratedMediaOnly(t *testing.T) {
	metadata := []any{nil, float64(1), "generated.png", "https://lh3.googleusercontent.com/generated-fixture", nil, "image/png", []any{float64(1024), float64(768), float64(12345)}}
	entry := []any{[]any{nil, nil, nil, metadata}}
	mediaSlot := make([]any, protocol.V1GeneratedMediaGroupIndex+1)
	mediaSlot[protocol.V1GeneratedMediaGroupIndex] = []any{[]any{entry}}
	candidate := make([]any, protocol.V1CandidateGeneratedMediaIndex+1)
	candidate[protocol.V1CandidateChoiceIDIndex] = "choice-image"
	candidate[protocol.V1CandidateContentPartsIndex] = []any{""}
	candidate[protocol.V1CandidateGeneratedMediaIndex] = mediaSlot
	payload := make([]any, protocol.V1ResponseCandidatesIndex+1)
	payload[protocol.V1ResponseConversationIDIndex] = "conversation-image"
	payload[protocol.V1ResponseCandidatesIndex] = []any{candidate}
	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal([]any{[]any{protocol.V1RecordNameWRBFR, "rpc", string(payloadJSON)}})
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeGenerateResponse(body)
	if err != nil {
		t.Fatalf("DecodeGenerateResponse() error = %v", err)
	}
	want := []GeneratedMediaMetadata{{
		URI:       "https://lh3.googleusercontent.com/generated-fixture",
		Name:      "generated.png",
		MIMEType:  "image/png",
		Width:     1024,
		Height:    768,
		SizeBytes: 12345,
	}}
	if !reflect.DeepEqual(decoded.Media, want) {
		t.Fatalf("decoded media = %#v, want %#v", decoded.Media, want)
	}
}

func TestDecodeGenerateResponseReturnsSafeErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		body []byte
		code domain.ErrorCode
	}{
		{name: "malformed record", body: loadResponseFixture(t, "malformed_record.txt"), code: domain.ErrorUpstreamProtocolChanged},
		{name: "Bard error", body: []byte(`[["wrb.fr",null,null,null,null,[13,null,[["type.googleapis.com/assistant.boq.bard.application.BardErrorInfo",[1152]]]]],["di",2461]]`), code: domain.ErrorUpstreamForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := DecodeGenerateResponse(tc.body)
			var decodeErr *ResponseDecodeError
			if !errors.As(err, &decodeErr) || decodeErr.Code != tc.code {
				t.Fatalf("DecodeGenerateResponse() error = %#v, want code %s", err, tc.code)
			}
			if err.Error() != "Gemini Web response decode failed: "+string(tc.code) {
				t.Fatalf("safe error = %q", err.Error())
			}
		})
	}
}

func TestSplitThoughtAndTextPreservesResponseText(t *testing.T) {
	thought, text := splitThoughtAndText("Hello <ctrl94>thought\nreasoning\n<ctrl95>answer")
	if thought != "reasoning" || text != "Hello answer" {
		t.Fatalf("splitThoughtAndText() = (%q, %q)", thought, text)
	}
}

func loadResponseFixture(t *testing.T, name string) []byte {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(projectRoot(t), "fixtures", "response", name))
	if err != nil {
		t.Fatal(err)
	}
	return body
}
