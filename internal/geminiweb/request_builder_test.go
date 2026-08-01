package geminiweb

import (
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"strings"
	"testing"
	"time"

	"gemini-web-runtime/internal/domain"
	"gemini-web-runtime/internal/geminiweb/protocol"
)

func TestBuildGenerateReverseRequestUsesDynamicSessionAndResolvedModel(t *testing.T) {
	request := builderRequest()
	request.Conversation = &domain.ConversationState{
		AccountID:      "primary",
		ConversationID: "conversation-1",
		ResponseID:     "response-1",
		ChoiceID:       "choice-1",
		ModelID:        "gemini-fixture",
		ProfileVersion: protocol.ProfileNameV1,
	}
	built, err := BuildGenerateReverseRequest(GenerateBuildInput{
		Request:       request,
		AccountID:     "primary",
		ResolvedModel: domain.ResolvedModel{ID: "gemini-fixture", AccountID: "primary"},
		Session:       builderSession("primary"),
		AuthUser:      "2",
	})
	if err != nil {
		t.Fatalf("BuildGenerateReverseRequest() error = %v", err)
	}
	if built.ProfileVersion != protocol.ProfileNameV1 || !strings.HasPrefix(built.UpstreamRequestID, "req_") {
		t.Fatalf("built request metadata = %#v", built)
	}
	if got, want := built.Request.URL.Path, "/u/2"+protocol.GenerateRPCPathV1; got != want {
		t.Fatalf("reverse URL path = %q, want %q", got, want)
	}
	query := built.Request.URL.Query()
	if query.Get(protocol.QueryBuildLabelV1) != "fixture-build" || query.Get(protocol.QueryXSRFV1) != "fixture-xsrf" || query.Get(protocol.QuerySessionIDV1) != "fixture-session" || query.Get(protocol.QueryLanguageV1) != "vi" || query.Get(protocol.QueryResponseTypeV1) != protocol.ResponseTypeChunkV1 || query.Get(protocol.QueryRequestIDV1) != built.UpstreamRequestID {
		t.Fatalf("reverse query = %q", built.Request.URL.RawQuery)
	}
	if built.Request.Headers != nil && built.Request.Headers.Get("Cookie") != "" {
		t.Fatal("canonical builder must not attach a cookie header")
	}
	payload := decodeBuiltPayload(t, built)
	if got, want := payload[protocol.V1GenerateFieldModel], "gemini-fixture"; got != want {
		t.Fatalf("payload model = %#v, want %q", got, want)
	}
	if got, want := payload[protocol.V1GenerateFieldRequestID], built.UpstreamRequestID; got != want {
		t.Fatalf("payload request ID = %#v, want %q", got, want)
	}
	message := arrayAt(t, payload, protocol.V1GenerateFieldMessage)
	if got, want := message[protocol.V1GenerateMessageText], "<runtime-role:user>\nhello"; got != want {
		t.Fatalf("message text = %#v, want %q", got, want)
	}
	metadata := arrayAt(t, payload, protocol.V1GenerateFieldConversationMetadata)
	if got, want := metadata[protocol.V1ConversationID], "conversation-1"; got != want {
		t.Fatalf("conversation ID = %#v, want %q", got, want)
	}
	if got, want := metadata[protocol.V1ConversationResponseID], "response-1"; got != want {
		t.Fatalf("response ID = %#v, want %q", got, want)
	}
	if got, want := metadata[protocol.V1ConversationChoiceID], "choice-1"; got != want {
		t.Fatalf("choice ID = %#v, want %q", got, want)
	}
}

func TestBuildGenerateReverseRequestUsesProfileOwnedFileReferenceShape(t *testing.T) {
	request := builderRequest()
	request.Input[0].Parts = append(request.Input[0].Parts, domain.Part{
		Type: domain.PartTypeFileRef,
		FileRef: &domain.FileRef{
			ID:       "uploaded-file-id",
			Name:     "report.pdf",
			MIMEType: "application/pdf",
		},
	})
	built, err := BuildGenerateReverseRequest(GenerateBuildInput{
		Request:       request,
		AccountID:     "primary",
		ResolvedModel: domain.ResolvedModel{ID: "gemini-fixture", AccountID: "primary"},
		Session:       builderSession("primary"),
	})
	if err != nil {
		t.Fatalf("BuildGenerateReverseRequest() error = %v", err)
	}
	message := arrayAt(t, decodeBuiltPayload(t, built), protocol.V1GenerateFieldMessage)
	attachments := arrayAt(t, message, protocol.V1GenerateMessageAttachmentList)
	if len(attachments) != 1 {
		t.Fatalf("attachment count = %d, want 1", len(attachments))
	}
	attachment := arrayAt(t, attachments, 0)
	reference := arrayAt(t, attachment, protocol.V1GenerateAttachmentReference)
	if got, want := reference[protocol.V1GenerateAttachmentReferenceID], "uploaded-file-id"; got != want {
		t.Fatalf("attachment ID = %#v, want %q", got, want)
	}
	if got, want := attachment[protocol.V1GenerateAttachmentName], "report.pdf"; got != want {
		t.Fatalf("attachment name = %#v, want %q", got, want)
	}
}

func TestBuildGenerateReverseRequestFailsClosedForUnsupportedOptions(t *testing.T) {
	temperature := 0.2
	maxOutput := 20
	for _, tc := range []struct {
		name  string
		apply func(*domain.GenerateRequest)
		field string
	}{
		{name: "reasoning", apply: func(request *domain.GenerateRequest) { request.Options.ReasoningEffort = "high" }, field: "options.reasoning_effort"},
		{name: "image output", apply: func(request *domain.GenerateRequest) { request.Options.ImageOutput = true }, field: "options.image_output"},
		{name: "temperature", apply: func(request *domain.GenerateRequest) { request.Options.Temperature = &temperature }, field: "options.temperature"},
		{name: "max output", apply: func(request *domain.GenerateRequest) { request.Options.MaxOutputTokens = &maxOutput }, field: "options.max_output_tokens"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := builderRequest()
			tc.apply(&request)
			_, err := BuildGenerateReverseRequest(GenerateBuildInput{
				Request:       request,
				AccountID:     "primary",
				ResolvedModel: domain.ResolvedModel{ID: "gemini-fixture", AccountID: "primary"},
				Session:       builderSession("primary"),
			})
			var buildErr *RequestBuildError
			if !errors.As(err, &buildErr) || buildErr.Code != domain.ErrorInvalidRequest || buildErr.Field != tc.field {
				t.Fatalf("BuildGenerateReverseRequest() error = %#v, want invalid request for %s", err, tc.field)
			}
		})
	}
}

func TestBuildGenerateReverseRequestAllowsEmptyToolOptInAndEncodesValidatedTools(t *testing.T) {
	t.Run("empty opt in remains text only", func(t *testing.T) {
		request := builderRequest()
		request.Options.AllowEmulatedTool = true
		built, err := BuildGenerateReverseRequest(GenerateBuildInput{
			Request:       request,
			AccountID:     "primary",
			ResolvedModel: domain.ResolvedModel{ID: "gemini-fixture", AccountID: "primary"},
			Session:       builderSession("primary"),
		})
		if err != nil {
			t.Fatalf("BuildGenerateReverseRequest() error = %v", err)
		}
		message := arrayAt(t, decodeBuiltPayload(t, built), protocol.V1GenerateFieldMessage)
		if got, want := message[protocol.V1GenerateMessageText], "<runtime-role:user>\nhello"; got != want {
			t.Fatalf("empty opt-in message = %#v, want %q", got, want)
		}
	})

	t.Run("declared tools require and use one request plan", func(t *testing.T) {
		request := toolTestRequest()
		plan, err := PrepareToolEmulation(request, enabledToolEmulationConfig())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := BuildGenerateReverseRequest(GenerateBuildInput{
			Request:       request,
			AccountID:     "primary",
			ResolvedModel: domain.ResolvedModel{ID: "gemini-fixture", AccountID: "primary"},
			Session:       builderSession("primary"),
		}); err == nil {
			t.Fatal("declared tools unexpectedly built without a request-scoped plan")
		}
		built, err := BuildGenerateReverseRequest(GenerateBuildInput{
			Request:       request,
			AccountID:     "primary",
			ResolvedModel: domain.ResolvedModel{ID: "gemini-fixture", AccountID: "primary"},
			Session:       builderSession("primary"),
			ToolPlan:      plan,
		})
		if err != nil {
			t.Fatalf("BuildGenerateReverseRequest() error = %v", err)
		}
		message := arrayAt(t, decodeBuiltPayload(t, built), protocol.V1GenerateFieldMessage)
		text, ok := message[protocol.V1GenerateMessageText].(string)
		if !ok || !strings.Contains(text, `<GWR_TOOL_CALLS nonce="`+plan.nonceValue()+`">`) || !strings.Contains(text, "search_documents") {
			t.Fatalf("tool bridge prompt = %#v", message)
		}
	})
}

func decodeBuiltPayload(t *testing.T, built BuiltGenerateRequest) []any {
	t.Helper()
	body, err := io.ReadAll(built.Request.Body)
	if err != nil {
		t.Fatal(err)
	}
	form, err := url.ParseQuery(string(body))
	if err != nil {
		t.Fatal(err)
	}
	var outer []any
	if err := json.Unmarshal([]byte(form.Get(protocol.FormRequestV1)), &outer); err != nil {
		t.Fatal(err)
	}
	serializedPayload, ok := outer[protocol.V1OuterEnvelopeSerializedPayloadIndex].(string)
	if !ok {
		t.Fatalf("outer payload = %#v", outer)
	}
	var payload []any
	if err := json.Unmarshal([]byte(serializedPayload), &payload); err != nil {
		t.Fatal(err)
	}
	return payload
}

func arrayAt(t *testing.T, values []any, index int) []any {
	t.Helper()
	if len(values) <= index {
		t.Fatalf("array length = %d, need index %d", len(values), index)
	}
	result, ok := values[index].([]any)
	if !ok {
		t.Fatalf("array[%d] = %T, want []any", index, values[index])
	}
	return result
}

func builderRequest() domain.GenerateRequest {
	return domain.GenerateRequest{
		RequestID:     "canonical-request",
		AccountPolicy: domain.AccountPolicy{Mode: domain.AccountPolicyAuto},
		ModelSelector: domain.ModelSelector{Mode: domain.ModelSelectorPolicy, Value: "auto"},
		Input: []domain.Message{{
			Role:  domain.RoleUser,
			Parts: []domain.Part{{Type: domain.PartTypeText, Text: "hello"}},
		}},
		Options: domain.GenerateOptions{Stream: false, ImageOutput: false},
	}
}

func builderSession(accountID string) *SessionSnapshot {
	createdAt := time.Unix(1_700_000_000, 0).UTC()
	return &SessionSnapshot{
		accountID:     accountID,
		xsrfToken:     "fixture-xsrf",
		buildLabel:    "fixture-build",
		sessionID:     "fixture-session",
		language:      "vi",
		cookieVersion: "fixture-cookie-version",
		createdAt:     createdAt,
		expiresAt:     createdAt.Add(time.Hour),
	}
}
