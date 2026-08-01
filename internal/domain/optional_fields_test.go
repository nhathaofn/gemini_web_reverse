package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestOptionalResponseAndFinishFieldsRoundTripIndependently(t *testing.T) {
	tests := []struct {
		name             string
		responseID       string
		finishReason     string
		wantResponseID   bool
		wantFinishReason bool
	}{
		{name: "both fields", responseID: "verified-response", finishReason: "verified-reason", wantResponseID: true, wantFinishReason: true},
		{name: "response ID only", responseID: "verified-response", wantResponseID: true},
		{name: "finish reason only", finishReason: "verified-reason", wantFinishReason: true},
		{name: "neither field"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			conversation := ConversationState{
				AccountID:      "account-1",
				ConversationID: "conversation-1",
				ResponseID:     test.responseID,
			}
			event := NewEvent(1, "request-1", EventResponseCompleted)
			event.FinishReason = test.finishReason

			conversationJSON, err := json.Marshal(conversation)
			if err != nil {
				t.Fatal(err)
			}
			eventJSON, err := json.Marshal(event)
			if err != nil {
				t.Fatal(err)
			}
			assertJSONFieldPresence(t, conversationJSON, "response_id", test.wantResponseID)
			assertJSONFieldPresence(t, eventJSON, "finish_reason", test.wantFinishReason)

			var decodedConversation ConversationState
			if err := decodeStrictJSON(conversationJSON, &decodedConversation); err != nil {
				t.Fatal(err)
			}
			if decodedConversation.ResponseID != test.responseID {
				t.Fatalf("response_id = %q, want %q", decodedConversation.ResponseID, test.responseID)
			}
			var decodedEvent Event
			if err := decodeStrictJSON(eventJSON, &decodedEvent); err != nil {
				t.Fatal(err)
			}
			if decodedEvent.FinishReason != test.finishReason {
				t.Fatalf("finish_reason = %q, want %q", decodedEvent.FinishReason, test.finishReason)
			}
		})
	}
}

func TestOptionalResponseAndFinishFieldsAcceptAbsence(t *testing.T) {
	var conversation ConversationState
	if err := decodeStrictJSON([]byte(`{"account_id":"account-1","conversation_id":"conversation-1"}`), &conversation); err != nil {
		t.Fatalf("conversation absent fields rejected: %v", err)
	}
	if conversation.ResponseID != "" {
		t.Fatalf("absent response_id = %q, want empty Go value", conversation.ResponseID)
	}

	var event Event
	if err := decodeStrictJSON([]byte(`{"sequence":1,"request_id":"request-1","engine":"gemini_web_reverse","type":"response.completed"}`), &event); err != nil {
		t.Fatalf("event absent fields rejected: %v", err)
	}
	if err := event.Validate(); err != nil {
		t.Fatalf("completed event without finish_reason rejected: %v", err)
	}
	if event.FinishReason != "" {
		t.Fatalf("absent finish_reason = %q, want empty Go value", event.FinishReason)
	}
}

func TestOptionalResponseAndFinishFieldsRejectWrongTypes(t *testing.T) {
	var conversation ConversationState
	if err := decodeStrictJSON([]byte(`{"account_id":"account-1","conversation_id":"conversation-1","response_id":7}`), &conversation); err == nil {
		t.Fatal("numeric response_id unexpectedly accepted")
	}

	var event Event
	if err := decodeStrictJSON([]byte(`{"sequence":1,"request_id":"request-1","engine":"gemini_web_reverse","type":"response.completed","finish_reason":7}`), &event); err == nil {
		t.Fatal("numeric finish_reason unexpectedly accepted")
	}
}

func TestOptionalFieldsNeverSerializeEmptyStrings(t *testing.T) {
	conversationJSON, err := json.Marshal(ConversationState{
		AccountID:      "account-1",
		ConversationID: "conversation-1",
		ResponseID:     "",
	})
	if err != nil {
		t.Fatal(err)
	}
	event := NewEvent(1, "request-1", EventResponseCompleted)
	eventJSON, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(conversationJSON), `"response_id":""`) {
		t.Fatalf("empty response_id serialized: %s", conversationJSON)
	}
	if strings.Contains(string(eventJSON), `"finish_reason":""`) {
		t.Fatalf("empty finish_reason serialized: %s", eventJSON)
	}
}

func assertJSONFieldPresence(t *testing.T, data []byte, field string, want bool) {
	t.Helper()
	var object map[string]any
	if err := json.Unmarshal(data, &object); err != nil {
		t.Fatal(err)
	}
	_, found := object[field]
	if found != want {
		t.Fatalf("field %q present=%t, want %t in %s", field, found, want, data)
	}
}

func decodeStrictJSON(data []byte, target any) error {
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	return decoder.Decode(target)
}
