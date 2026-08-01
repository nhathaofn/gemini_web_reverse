package geminiweb

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"gemini-web-runtime/internal/domain"
	"gemini-web-runtime/internal/geminiweb/protocol"
)

func TestGeminiWebReverseProviderGeneratesThroughOneFixedReverseRequest(t *testing.T) {
	store := testCredentialStore(t, `{"cookie":"SID=test-session"}`)
	generateCalls := 0
	client, err := NewClient(ClientConfig{
		AccountID: "primary",
		RoundTripper: roundTripperFunc(func(request *http.Request) (*http.Response, error) {
			switch {
			case strings.HasSuffix(request.URL.Path, protocol.BootstrapAppPathV1):
				return bootstrapResponse(request), nil
			case strings.HasSuffix(request.URL.Path, protocol.GenerateRPCPathV1):
				generateCalls++
				if request.Method != http.MethodPost {
					t.Fatalf("reverse generate method = %s, want POST", request.Method)
				}
				if _, err := io.ReadAll(request.Body); err != nil {
					t.Fatal(err)
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader(string(loadResponseFixture(t, "non_stream_complete.txt")))),
					Request:    request,
				}, nil
			default:
				return nil, &ReverseTransportError{Code: domain.ErrorUpstreamProtocolChanged}
			}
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
		t.Fatalf("session.Refresh() error = %v", err)
	}
	provider, err := NewGeminiWebReverseProvider(client, session)
	if err != nil {
		t.Fatal(err)
	}
	result, err := provider.Generate(context.Background(), builderRequest(), domain.ResolvedModel{ID: "gemini-fixture", AccountID: "primary"})
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	if generateCalls != 1 {
		t.Fatalf("fixed reverse generation calls = %d, want 1", generateCalls)
	}
	if result.Decoded.Text != "answer" || result.Decoded.ConversationID != "conversation-1" || result.ProfileVersion != protocol.ProfileNameV1 {
		t.Fatalf("provider result = %#v", result)
	}
}
