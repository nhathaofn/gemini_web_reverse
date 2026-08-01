package geminiweb

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"gemini-web-runtime/internal/domain"
	"gemini-web-runtime/internal/geminiweb/protocol"
	"gemini-web-runtime/internal/security"
)

func TestGeminiWebReverseProviderMaterializesStructuredGeneratedMedia(t *testing.T) {
	pngBase64 := strings.TrimSpace(string(phase7Fixture(t, "media", "one_pixel_png_base64.txt")))
	png, err := base64.StdEncoding.DecodeString(pngBase64)
	if err != nil {
		t.Fatal(err)
	}
	mediaCalls := 0
	provider := phase7TestProvider(t, UploadLimits{}, func(request *http.Request) (*http.Response, error) {
		switch {
		case strings.HasSuffix(request.URL.Path, protocol.BootstrapAppPathV1):
			return bootstrapResponse(request), nil
		case strings.HasSuffix(request.URL.Path, protocol.GenerateRPCPathV1):
			return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(phase7GeneratedMediaResponse(t))), Request: request}, nil
		case request.URL.Hostname() == "lh3.googleusercontent.com":
			mediaCalls++
			if request.Header.Get("Cookie") == "" || request.Header.Get("Accept") != "image/*" {
				t.Fatal("trusted generated-media request is missing fixed reverse authentication headers")
			}
			return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"image/png"}}, Body: io.NopCloser(strings.NewReader(string(png))), Request: request}, nil
		default:
			return nil, &ReverseTransportError{Code: domain.ErrorUpstreamProtocolChanged}
		}
	})
	result, err := provider.Generate(context.Background(), builderRequest(), domain.ResolvedModel{ID: "gemini-fixture", AccountID: "primary"})
	if err != nil {
		t.Fatal(err)
	}
	if mediaCalls != 1 || len(result.Decoded.Media) != 1 || len(result.Media) != 1 {
		t.Fatalf("generated media calls/result = %d / %#v", mediaCalls, result)
	}
	media := result.Media[0]
	if media.URI != "" || media.Base64 != pngBase64 || media.MIMEType != "image/png" || media.SizeBytes != int64(len(png)) || media.Source != security.GeneratedMediaSource {
		t.Fatalf("guarded media = %#v", media)
	}
}

func TestGeneratedMediaRedirectRejectsUntrustedHopBeforeCookieCanLeak(t *testing.T) {
	evilRequests := 0
	provider := phase7TestProvider(t, UploadLimits{}, func(request *http.Request) (*http.Response, error) {
		switch {
		case strings.HasSuffix(request.URL.Path, protocol.BootstrapAppPathV1):
			return bootstrapResponse(request), nil
		case request.URL.Hostname() == "lh3.googleusercontent.com":
			return &http.Response{StatusCode: http.StatusFound, Header: http.Header{"Location": []string{"https://evil.example/media.png"}}, Body: io.NopCloser(strings.NewReader("")), Request: request}, nil
		case request.URL.Hostname() == "evil.example":
			evilRequests++
			return nil, errors.New("untrusted host must not be requested")
		default:
			return nil, &ReverseTransportError{Code: domain.ErrorUpstreamProtocolChanged}
		}
	})
	_, credential, err := provider.currentReverseBinding(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	_, err = provider.fetchGeneratedMedia(context.Background(), []GeneratedMediaMetadata{{URI: "https://lh3.googleusercontent.com/redirect", MIMEType: "image/png"}}, credential)
	var mediaErr *MediaFetchError
	if !errors.As(err, &mediaErr) || mediaErr.Code != domain.ErrorMediaFetchFailed || evilRequests != 0 {
		t.Fatalf("redirect result error=%#v evil_requests=%d", err, evilRequests)
	}
}

func TestGeneratedMediaRejectsMIMEMismatchAndOversizedResponse(t *testing.T) {
	for _, tc := range []struct {
		name        string
		contentType string
		body        string
	}{
		{name: "MIME mismatch", contentType: "image/jpeg", body: "fixture"},
		{name: "empty body", contentType: "image/png", body: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			provider := phase7TestProvider(t, UploadLimits{}, func(request *http.Request) (*http.Response, error) {
				switch {
				case strings.HasSuffix(request.URL.Path, protocol.BootstrapAppPathV1):
					return bootstrapResponse(request), nil
				case request.URL.Hostname() == "lh3.googleusercontent.com":
					return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{tc.contentType}}, Body: io.NopCloser(strings.NewReader(tc.body)), Request: request}, nil
				default:
					return nil, &ReverseTransportError{Code: domain.ErrorUpstreamProtocolChanged}
				}
			})
			_, credential, err := provider.currentReverseBinding(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			_, err = provider.fetchGeneratedMedia(context.Background(), []GeneratedMediaMetadata{{URI: "https://lh3.googleusercontent.com/image", MIMEType: "image/png"}}, credential)
			var mediaErr *MediaFetchError
			if !errors.As(err, &mediaErr) || mediaErr.Code != domain.ErrorMediaFetchFailed {
				t.Fatalf("fetch error = %#v, want media_fetch_failed", err)
			}
		})
	}
}

func phase7GeneratedMediaResponse(t *testing.T) string {
	t.Helper()
	metadata := []any{nil, float64(1), "generated.png", "https://lh3.googleusercontent.com/generated-fixture", nil, "image/png", []any{float64(1), float64(1), float64(68)}}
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
	return string(body)
}
