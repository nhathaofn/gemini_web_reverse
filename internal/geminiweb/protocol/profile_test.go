package protocol

import (
	"encoding/json"
	"testing"
)

func TestCurrentProfileV1DeclaresReviewedFacts(t *testing.T) {
	profile := Current()
	if err := profile.Validate(); err != nil {
		t.Fatalf("Current().Validate() error = %v", err)
	}
	if profile.Name() != ProfileNameV1 {
		t.Fatalf("profile name = %q, want %q", profile.Name(), ProfileNameV1)
	}
	if profile.FixtureVersion() != FixtureVersionV1 {
		t.Fatalf("fixture version = %q, want %q", profile.FixtureVersion(), FixtureVersionV1)
	}
	rpc := profile.GenerateRPC()
	if rpc.Path != GenerateRPCPathV1 || rpc.FormRequestField != FormRequestV1 || rpc.QueryBuildLabel != QueryBuildLabelV1 {
		t.Fatalf("current RPC spec does not expose v1 constants: %#v", rpc)
	}
	fields := profile.BootstrapFields()
	if fields.XSRF != BootstrapFieldXSRFV1 || fields.BuildLabel != BootstrapFieldBuildLabelV1 {
		t.Fatalf("current bootstrap field spec does not expose v1 constants: %#v", fields)
	}
}

func TestCurrentProfileV1TemplateIsFreshAndHasNoModel(t *testing.T) {
	first := Current().NewGeneratePayloadTemplate()
	second := Current().NewGeneratePayloadTemplate()
	if len(first) != V1GeneratePayloadLength {
		t.Fatalf("template length = %d, want %d", len(first), V1GeneratePayloadLength)
	}
	if first[V1GenerateFieldModel] != nil {
		t.Fatal("profile template must not inject a static/default model")
	}
	if first[V1GenerateFieldRequestID] != nil || first[V1GenerateFieldMessage] != nil {
		t.Fatal("profile template must leave request-specific values empty")
	}
	first[V1GenerateFieldModel] = "fixture-model"
	if second[V1GenerateFieldModel] != nil {
		t.Fatal("template instances must not share mutable request state")
	}
}

func TestCurrentProfileV1OwnsOuterEnvelopePositions(t *testing.T) {
	encoded, err := Current().EncodeGenerateEnvelope(`["fixture"]`)
	if err != nil {
		t.Fatalf("EncodeGenerateEnvelope() error = %v", err)
	}
	var envelope []any
	if err := json.Unmarshal(encoded, &envelope); err != nil {
		t.Fatal(err)
	}
	if len(envelope) != V1OuterEnvelopeSerializedPayloadIndex+1 || envelope[V1OuterEnvelopeSerializedPayloadIndex] != `["fixture"]` {
		t.Fatalf("envelope = %#v, want serialized payload in named v1 slot", envelope)
	}
}

func TestCurrentProfileV1OwnsTextMessagePosition(t *testing.T) {
	message, err := Current().NewTextMessageContent("fixture")
	if err != nil {
		t.Fatalf("NewTextMessageContent() error = %v", err)
	}
	if len(message) != V1GenerateMessageText+1 || message[V1GenerateMessageText] != "fixture" {
		t.Fatalf("message = %#v, want text in named v1 slot", message)
	}
}
