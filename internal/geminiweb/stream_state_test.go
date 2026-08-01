package geminiweb

import (
	"errors"
	"testing"

	"gemini-web-runtime/internal/domain"
)

func TestStreamStateAllowsCandidateReplacementOnlyWhenItPreservesPrefix(t *testing.T) {
	state := NewStreamState()
	first, err := state.Apply(DecodedGenerateResponse{ChoiceID: "candidate-a", Text: "hello"})
	if err != nil || first.TextDelta != "hello" {
		t.Fatalf("first update = %#v, err = %v", first, err)
	}
	second, err := state.Apply(DecodedGenerateResponse{ChoiceID: "candidate-b", Text: "hello world"})
	if err != nil || second.TextDelta != " world" {
		t.Fatalf("second update = %#v, err = %v", second, err)
	}
	if state.Snapshot().ChoiceID != "candidate-b" {
		t.Fatalf("choice ID = %q", state.Snapshot().ChoiceID)
	}
}

func TestStreamStateRejectsCandidateReplacementThatChangesPrefix(t *testing.T) {
	state := NewStreamState()
	if _, err := state.Apply(DecodedGenerateResponse{ChoiceID: "candidate-a", Text: "hello"}); err != nil {
		t.Fatal(err)
	}
	_, err := state.Apply(DecodedGenerateResponse{ChoiceID: "candidate-b", Text: "goodbye"})
	var streamErr *StreamDecodeError
	if !errors.As(err, &streamErr) || streamErr.Code != domain.ErrorStreamDecodeFailed {
		t.Fatalf("error = %#v, want stream_decode_failed", err)
	}
}

func TestStreamStateRejectsGeneratedMediaPrefixMismatch(t *testing.T) {
	state := NewStreamState()
	if _, err := state.Apply(DecodedGenerateResponse{Media: []GeneratedMediaMetadata{{URI: "https://lh3.googleusercontent.com/first", MIMEType: "image/png"}}}); err != nil {
		t.Fatal(err)
	}
	_, err := state.Apply(DecodedGenerateResponse{Media: []GeneratedMediaMetadata{{URI: "https://lh3.googleusercontent.com/different", MIMEType: "image/png"}}})
	var streamErr *StreamDecodeError
	if !errors.As(err, &streamErr) || streamErr.Code != domain.ErrorStreamDecodeFailed {
		t.Fatalf("error = %#v, want stream_decode_failed", err)
	}
}
