package geminiweb

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"gemini-web-runtime/internal/domain"
	"gemini-web-runtime/internal/geminiweb/protocol"
	"gemini-web-runtime/internal/models"
)

func TestModelCapabilityProberUsesFixedReverseProtocolAndOnlyClaimsText(t *testing.T) {
	store := testCredentialStore(t, `{"cookie":"SID=test-session"}`)
	var generateRequestSeen bool
	client, err := NewClient(ClientConfig{
		AccountID: "primary",
		RoundTripper: roundTripperFunc(func(request *http.Request) (*http.Response, error) {
			if strings.HasSuffix(request.URL.Path, protocol.BootstrapAppPathV1) {
				return bootstrapResponse(request), nil
			}
			if strings.HasSuffix(request.URL.Path, protocol.GenerateRPCPathV1) {
				generateRequestSeen = true
				body, readErr := io.ReadAll(request.Body)
				if readErr != nil {
					t.Fatal(readErr)
				}
				form, parseErr := url.ParseQuery(string(body))
				if parseErr != nil || form.Get(protocol.FormRequestV1) == "" || form.Get(protocol.FormXSRFV1) == "" {
					t.Fatalf("invalid fixed reverse probe form: %q, %v", string(body), parseErr)
				}
				if request.URL.Query().Get(protocol.QueryBuildLabelV1) != "fixture-build" || request.URL.Query().Get(protocol.QueryResponseTypeV1) != protocol.ResponseTypeChunkV1 {
					t.Fatalf("invalid fixed reverse probe query: %q", request.URL.RawQuery)
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader(`[["wrb.fr","rpc","[]"]]`)),
					Request:    request,
				}, nil
			}
			return nil, &ReverseTransportError{Code: domain.ErrorUpstreamProtocolChanged}
		}),
	}, store)
	if err != nil {
		t.Fatal(err)
	}
	session, err := NewSessionManager(client, SessionManagerConfig{AccountID: "primary"})
	if err != nil {
		t.Fatal(err)
	}
	if err := session.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	prober, err := NewModelCapabilityProber(client, session)
	if err != nil {
		t.Fatal(err)
	}
	result, err := prober.ProbeCapabilities(context.Background(), "primary", "gemini-probe", models.Requirements{Text: true, ImageOutput: true})
	if err != nil {
		t.Fatalf("ProbeCapabilities() error = %v", err)
	}
	if !generateRequestSeen || !result.Entitled || !result.Healthy || !result.Capabilities.Text {
		t.Fatalf("probe result = %#v, generate request seen = %t", result, generateRequestSeen)
	}
	if result.Capabilities.ImageOutput || result.Capabilities.Reasoning || result.Capabilities.ToolEmulation {
		t.Fatalf("text probe invented optional capabilities: %#v", result.Capabilities)
	}
}
