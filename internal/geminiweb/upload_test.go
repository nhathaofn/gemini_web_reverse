package geminiweb

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gemini-web-runtime/internal/domain"
	"gemini-web-runtime/internal/geminiweb/protocol"
)

func TestGeminiWebReverseProviderMaterializesInlineDataThroughFixedContentPush(t *testing.T) {
	png := phase7Fixture(t, "upload", "one_pixel_png_base64.txt")
	uploadCalls := 0
	provider := phase7TestProvider(t, UploadLimits{}, func(request *http.Request) (*http.Response, error) {
		switch {
		case strings.HasSuffix(request.URL.Path, protocol.BootstrapAppPathV1):
			return bootstrapResponse(request), nil
		case request.URL.Hostname() == contentPushHost && request.URL.Path == "/upload":
			uploadCalls++
			if request.Method != http.MethodPost || request.Header.Get("Push-ID") != "fixture-push" || request.Header.Get("X-Tenant-Id") != "bard-storage" || request.Header.Get("Cookie") == "" {
				t.Fatalf("content-push request is missing fixed reverse fields")
			}
			mediaType, parameters, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
			if err != nil || mediaType != "multipart/form-data" {
				t.Fatalf("content-push content type = %q, %v", mediaType, err)
			}
			reader := multipart.NewReader(request.Body, parameters["boundary"])
			part, err := reader.NextPart()
			if err != nil {
				t.Fatal(err)
			}
			data, err := io.ReadAll(part)
			if err != nil || len(data) == 0 || part.FileName() != "runtime-upload-1.png" || part.Header.Get("Content-Type") != "image/png" {
				t.Fatalf("content-push part = name=%q type=%q bytes=%d err=%v", part.FileName(), part.Header.Get("Content-Type"), len(data), err)
			}
			return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("/uploaded/fixture")), Request: request}, nil
		default:
			return nil, &ReverseTransportError{Code: domain.ErrorUpstreamProtocolChanged}
		}
	})
	request := builderRequest()
	request.Input[0].Parts = append(request.Input[0].Parts, domain.Part{
		Type: domain.PartTypeInlineData,
		InlineData: &domain.InlineData{
			MIMEType: "image/png",
			Data:     strings.TrimSpace(string(png)),
		},
	})
	materialized, err := provider.materializeInlineData(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	if uploadCalls != 1 {
		t.Fatalf("content-push calls = %d, want 1", uploadCalls)
	}
	part := materialized.Input[0].Parts[1]
	if part.Type != domain.PartTypeFileRef || part.FileRef == nil || part.FileRef.ID != "/uploaded/fixture" || part.FileRef.MIMEType != "image/png" || part.FileRef.Name != "runtime-upload-1.png" {
		t.Fatalf("materialized part = %#v", part)
	}
	if request.Input[0].Parts[1].Type != domain.PartTypeInlineData {
		t.Fatal("materialization mutated the canonical caller request")
	}
}

func TestInlineUploadRejectsInvalidMIMEAndLimitsBeforeNetwork(t *testing.T) {
	uploadCalls := 0
	provider := phase7TestProvider(t, UploadLimits{MaxFiles: 1, MaxFileBytes: 5, MaxTotalBytes: 5}, func(request *http.Request) (*http.Response, error) {
		if strings.HasSuffix(request.URL.Path, protocol.BootstrapAppPathV1) {
			return bootstrapResponse(request), nil
		}
		uploadCalls++
		return nil, &ReverseTransportError{Code: domain.ErrorInternal}
	})
	for _, part := range []domain.Part{
		{Type: domain.PartTypeInlineData, InlineData: &domain.InlineData{MIMEType: "application/pdf", Data: base64.StdEncoding.EncodeToString([]byte("plain"))}},
		{Type: domain.PartTypeInlineData, InlineData: &domain.InlineData{MIMEType: "text/plain", Data: base64.StdEncoding.EncodeToString([]byte("too-long"))}},
	} {
		request := builderRequest()
		request.Input[0].Parts = append(request.Input[0].Parts, part)
		_, err := provider.materializeInlineData(context.Background(), request)
		var uploadErr *UploadError
		if !errors.As(err, &uploadErr) || uploadErr.Code != domain.ErrorInvalidRequest {
			t.Fatalf("materialize error = %#v, want invalid request UploadError", err)
		}
	}
	if uploadCalls != 0 {
		t.Fatalf("content-push calls = %d, want none for rejected input", uploadCalls)
	}
}

func TestInlineUploadDoesNotTruncateBase64AndHonorsCancellation(t *testing.T) {
	data, err := decodeInlineBase64(base64.StdEncoding.EncodeToString([]byte("12345")), 5)
	if err != nil || string(data) != "12345" {
		t.Fatalf("boundary base64 decode = %q, %v", data, err)
	}
	if _, err := decodeInlineBase64(base64.StdEncoding.EncodeToString([]byte("123456")), 5); err == nil {
		t.Fatal("oversized base64 unexpectedly succeeded")
	}
	provider := phase7TestProvider(t, UploadLimits{}, func(request *http.Request) (*http.Response, error) {
		if strings.HasSuffix(request.URL.Path, protocol.BootstrapAppPathV1) {
			return bootstrapResponse(request), nil
		}
		return nil, &ReverseTransportError{Code: domain.ErrorInternal}
	})
	request := builderRequest()
	request.Input[0].Parts = append(request.Input[0].Parts, domain.Part{Type: domain.PartTypeInlineData, InlineData: &domain.InlineData{MIMEType: "text/plain", Data: base64.StdEncoding.EncodeToString([]byte("hello"))}})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = provider.materializeInlineData(ctx, request)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("materialize cancellation error = %v", err)
	}
}

func phase7TestProvider(t *testing.T, limits UploadLimits, handler func(*http.Request) (*http.Response, error)) *GeminiWebReverseProvider {
	t.Helper()
	store := testCredentialStore(t, `{"cookie":"SID=test-session"}`)
	client, err := NewClient(ClientConfig{AccountID: "primary", RoundTripper: roundTripperFunc(handler)}, store)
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
	provider, err := NewGeminiWebReverseProvider(client, session, GeminiWebReverseProviderConfig{UploadLimits: limits})
	if err != nil {
		t.Fatal(err)
	}
	return provider
}

func phase7Fixture(t *testing.T, directory, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(projectRoot(t), "fixtures", directory, name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}
