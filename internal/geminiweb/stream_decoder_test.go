package geminiweb

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"gemini-web-runtime/internal/domain"
	"gemini-web-runtime/internal/geminiweb/protocol"
)

func TestStreamDecoderEmitsDeltasFromSplitUpstreamRecords(t *testing.T) {
	body, err := os.ReadFile(filepath.Join("..", "..", "fixtures", "stream", "split_records.txt"))
	if err != nil {
		t.Fatal(err)
	}
	decoder := NewStreamDecoder()
	var updates []StreamUpdate
	for _, chunk := range [][]byte{body[:5], body[5:46], body[46:113], body[113:]} {
		batch, err := decoder.Push(chunk)
		if err != nil {
			t.Fatal(err)
		}
		updates = append(updates, batch...)
	}
	finalUpdates, err := decoder.Close()
	if err != nil {
		t.Fatal(err)
	}
	updates = append(updates, finalUpdates...)
	if got := streamTextDeltas(updates); !equalStrings(got, []string{"Hel", "lo", " world"}) {
		t.Fatalf("text deltas = %#v", got)
	}
	if state := decoder.State(); state.Text != "Hello world" || state.ConversationID != "conversation-1" || state.ChoiceID != "choice-1" {
		t.Fatalf("state = %#v", state)
	}
}

func TestStreamDecoderConsumesLengthFramedRecordSplitAcrossChunks(t *testing.T) {
	record := streamRecord(t, "conversation-1", "choice-1", "length framed")
	body := []byte(")]}'\n" + strconv.Itoa(len(record)) + "\n" + record + "\n")
	decoder := NewStreamDecoder()
	for _, chunk := range [][]byte{body[:7], body[7:12], body[12 : len(body)-2], body[len(body)-2:]} {
		if _, err := decoder.Push(chunk); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := decoder.Close(); err != nil {
		t.Fatal(err)
	}
	if got := decoder.State().Text; got != "length framed" {
		t.Fatalf("state text = %q", got)
	}
}

func TestStreamDecoderSeparatesThoughtAndTextDeltas(t *testing.T) {
	decoder := NewStreamDecoder()
	first := streamRecord(t, "conversation-1", "choice-1", protocol.ThoughtStartV1+"reason"+protocol.ThoughtEndV1+"answer")
	second := streamRecord(t, "conversation-1", "choice-1", protocol.ThoughtStartV1+"reasoning"+protocol.ThoughtEndV1+"answer more")
	updates, err := decoder.Push([]byte(first + "\n" + second + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decoder.Close(); err != nil {
		t.Fatal(err)
	}
	var text, thought []string
	for _, update := range updates {
		if update.TextDelta != "" {
			text = append(text, update.TextDelta)
		}
		if update.ThoughtDelta != "" {
			thought = append(thought, update.ThoughtDelta)
		}
	}
	if !equalStrings(text, []string{"answer", " more"}) || !equalStrings(thought, []string{"reason", "ing"}) {
		t.Fatalf("text=%#v thought=%#v", text, thought)
	}
}

func TestStreamDecoderRejectsCumulativePrefixMismatch(t *testing.T) {
	decoder := NewStreamDecoder()
	if _, err := decoder.Push([]byte(streamRecord(t, "conversation-1", "choice-1", "first answer") + "\n")); err != nil {
		t.Fatal(err)
	}
	_, err := decoder.Push([]byte(streamRecord(t, "conversation-1", "choice-1", "different answer") + "\n"))
	var streamErr *StreamDecodeError
	if !errors.As(err, &streamErr) || streamErr.Code != domain.ErrorStreamDecodeFailed {
		t.Fatalf("error = %#v, want stream_decode_failed", err)
	}
}

func TestStreamDecoderRejectsMalformedFraming(t *testing.T) {
	body, err := os.ReadFile(filepath.Join("..", "..", "fixtures", "stream", "malformed_record.txt"))
	if err != nil {
		t.Fatal(err)
	}
	decoder := NewStreamDecoder()
	_, err = decoder.Push(body)
	var decodeErr *ResponseDecodeError
	if !errors.As(err, &decodeErr) || decodeErr.Code != domain.ErrorUpstreamProtocolChanged {
		t.Fatalf("error = %#v, want upstream_protocol_changed", err)
	}
	if state := decoder.State(); state.ResponseID != "" || state.FinishReason != "" {
		t.Fatalf("protocol drift synthesized optional fields: %#v", state)
	}
}

func streamRecord(t *testing.T, conversationID, choiceID, text string) string {
	t.Helper()
	payload := make([]any, protocol.V1ResponseCandidatesIndex+1)
	payload[protocol.V1ResponseConversationIDIndex] = conversationID
	payload[protocol.V1ResponseCandidatesIndex] = []any{[]any{choiceID, []any{text}}}
	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	record, err := json.Marshal([]any{[]any{protocol.V1RecordNameWRBFR, "rpc", string(payloadJSON)}})
	if err != nil {
		t.Fatal(err)
	}
	return string(record)
}

func streamTextDeltas(updates []StreamUpdate) []string {
	values := make([]string, 0)
	for _, update := range updates {
		if update.TextDelta != "" {
			values = append(values, update.TextDelta)
		}
	}
	return values
}

func equalStrings(left, right []string) bool {
	return strings.Join(left, "\x00") == strings.Join(right, "\x00")
}
