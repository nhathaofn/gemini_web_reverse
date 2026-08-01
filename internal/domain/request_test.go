package domain

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestGenerateRequestJSONRoundTrip(t *testing.T) {
	temperature := 0.4
	maxOutputTokens := 256
	original := GenerateRequest{
		RequestID:     "req_01",
		AccountPolicy: AccountPolicy{Mode: AccountPolicyAuto},
		ModelSelector: ModelSelector{Mode: ModelSelectorPolicy, Value: "thinking"},
		Input: []Message{{
			Role: RoleUser,
			Parts: []Part{{
				Type: PartTypeText,
				Text: "Phân tích nội dung",
			}},
		}},
		Options: GenerateOptions{
			ReasoningEffort: "high",
			Temperature:     &temperature,
			MaxOutputTokens: &maxOutputTokens,
		},
		Metadata: map[string]string{"backend_chat_id": "chat_01"},
	}

	data, err := json.Marshal(original)
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}
	got, err := DecodeGenerateRequest(data)
	if err != nil {
		t.Fatalf("DecodeGenerateRequest() error = %v", err)
	}
	if !reflect.DeepEqual(got, original) {
		t.Fatalf("round trip mismatch\n got: %#v\nwant: %#v", got, original)
	}
}

func TestDecodeGenerateRequestRejectsUnknownRoleAndPart(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
	}{
		{
			name: "unknown role",
			body: `{
				"request_id":"req_01",
				"account":{"mode":"auto"},
				"model":{"mode":"policy","value":"auto"},
				"input":[{"role":"visitor","parts":[{"type":"text","text":"hello"}]}],
				"options":{"stream":false,"image_output":false},
				"conversation":null
			}`,
		},
		{
			name: "unknown part",
			body: `{
				"request_id":"req_01",
				"account":{"mode":"auto"},
				"model":{"mode":"policy","value":"auto"},
				"input":[{"role":"user","parts":[{"type":"binary","text":"hello"}]}],
				"options":{"stream":false,"image_output":false},
				"conversation":null
			}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := DecodeGenerateRequest([]byte(tc.body))
			var validationErr *RequestValidationError
			if !errors.As(err, &validationErr) {
				t.Fatalf("DecodeGenerateRequest() error = %v, want RequestValidationError", err)
			}
		})
	}
}

func TestDecodeGenerateRequestRejectsCredentialFields(t *testing.T) {
	for _, body := range []string{
		`{
			"request_id":"req_01",
			"account":{"mode":"auto"},
			"model":{"mode":"policy","value":"auto"},
			"input":[{"role":"user","parts":[{"type":"text","text":"hello"}]}],
			"options":{"stream":false,"image_output":false},
			"conversation":null,
			"cookie":"not-a-real-cookie"
		}`,
		`{
			"request_id":"req_01",
			"account":{"mode":"auto"},
			"model":{"mode":"policy","value":"auto"},
			"input":[{"role":"user","parts":[{"type":"text","text":"hello"}]}],
			"options":{"stream":false,"image_output":false},
			"conversation":null,
			"metadata":{"cookie":"not-a-real-cookie"}
		}`,
	} {
		_, err := DecodeGenerateRequest([]byte(body))
		var validationErr *RequestValidationError
		if !errors.As(err, &validationErr) {
			t.Fatalf("DecodeGenerateRequest() error = %v, want RequestValidationError", err)
		}
	}
}

func TestGenerateRequestRejectsCredentialLikeMetadataVariants(t *testing.T) {
	request := GenerateRequest{
		RequestID:     "req_01",
		AccountPolicy: AccountPolicy{Mode: AccountPolicyAuto},
		ModelSelector: ModelSelector{Mode: ModelSelectorPolicy, Value: "auto"},
		Input: []Message{{
			Role:  RoleUser,
			Parts: []Part{{Type: PartTypeText, Text: "hello"}},
		}},
		Options: GenerateOptions{Stream: false, ImageOutput: false},
	}
	for _, key := range []string{
		"cookie_header",
		"authorizationToken",
		"session_id",
		"x-xsrf-value",
		"sapisid_hash",
		"credential_reference",
	} {
		request.Metadata = map[string]string{key: "redacted"}
		var validationErr *RequestValidationError
		if err := request.Validate(); !errors.As(err, &validationErr) {
			t.Fatalf("Validate() error = %v, want RequestValidationError for metadata key %q", err, key)
		}
	}
	request.Metadata = map[string]string{"backend_chat_id": "chat_01"}
	if err := request.Validate(); err != nil {
		t.Fatalf("Validate() rejected safe metadata: %v", err)
	}
}

func TestPartRejectsUnsafeFileReferenceName(t *testing.T) {
	part := Part{
		Type: PartTypeFileRef,
		FileRef: &FileRef{
			ID:       "uploaded-file-id",
			Name:     "../credential.json",
			MIMEType: "application/pdf",
		},
	}
	if err := part.Validate("input[0].parts[0]"); err == nil {
		t.Fatal("unsafe file reference name unexpectedly passed validation")
	}
	part.FileRef.Name = "report.pdf"
	if err := part.Validate("input[0].parts[0]"); err != nil {
		t.Fatalf("safe file reference name rejected: %v", err)
	}
}

func TestDecodeGenerateRequestRequiresCanonicalEnvelopeFields(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
	}{
		{
			name: "missing options",
			body: `{
				"request_id":"req_01",
				"account":{"mode":"auto"},
				"model":{"mode":"policy","value":"auto"},
				"input":[{"role":"user","parts":[{"type":"text","text":"hello"}]}],
				"conversation":null
			}`,
		},
		{
			name: "missing stream option",
			body: `{
				"request_id":"req_01",
				"account":{"mode":"auto"},
				"model":{"mode":"policy","value":"auto"},
				"input":[{"role":"user","parts":[{"type":"text","text":"hello"}]}],
				"options":{"image_output":false},
				"conversation":null
			}`,
		},
		{
			name: "missing conversation",
			body: `{
				"request_id":"req_01",
				"account":{"mode":"auto"},
				"model":{"mode":"policy","value":"auto"},
				"input":[{"role":"user","parts":[{"type":"text","text":"hello"}]}],
				"options":{"stream":false,"image_output":false}
			}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := DecodeGenerateRequest([]byte(tc.body))
			var validationErr *RequestValidationError
			if !errors.As(err, &validationErr) {
				t.Fatalf("DecodeGenerateRequest() error = %v, want RequestValidationError", err)
			}
		})
	}
}

func TestGenerateRequestHasNoCredentialField(t *testing.T) {
	forbidden := map[string]struct{}{
		"cookie":        {},
		"cookies":       {},
		"authorization": {},
		"sapisid":       {},
		"credential":    {},
	}
	requestType := reflect.TypeOf(GenerateRequest{})
	for index := 0; index < requestType.NumField(); index++ {
		field := requestType.Field(index)
		jsonName := strings.Split(field.Tag.Get("json"), ",")[0]
		if _, found := forbidden[strings.ToLower(jsonName)]; found {
			t.Fatalf("GenerateRequest exposes forbidden field %q", jsonName)
		}
	}
}
