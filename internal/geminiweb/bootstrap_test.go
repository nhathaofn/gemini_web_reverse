package geminiweb

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestClientBootstrapUsesAuthUserPathAndSanitizedFixture(t *testing.T) {
	directory := t.TempDir()
	credentialPath := filepath.Join(directory, "credential.json")
	if err := os.WriteFile(credentialPath, []byte(`{"cookie":"SID=test-session"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(directory, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(credentialPath, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	store, err := NewCredentialStore(credentialPath, CredentialStoreOptions{})
	if err != nil {
		t.Fatal(err)
	}
	client, err := NewClient(ClientConfig{
		AccountID: "primary",
		AuthUser:  "1",
		RoundTripper: roundTripperFunc(func(request *http.Request) (*http.Response, error) {
			if got, want := request.URL.Path, "/u/1/app"; got != want {
				t.Fatalf("bootstrap path = %q, want %q", got, want)
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(`{"SNlM0e":"fixture-xsrf","cfb2h":"fixture-build","FdrFJe":"fixture-session","qKIAYe":"fixture-push","TuX5cc":"en","models":["gemini-fixture"]}`)),
				Header:     make(http.Header),
				Request:    request,
			}, nil
		}),
	}, store)
	if err != nil {
		t.Fatal(err)
	}
	data, err := client.Bootstrap(context.Background())
	if err != nil {
		t.Fatalf("Bootstrap() error = %v", err)
	}
	if data.BuildLabel != "fixture-build" {
		t.Fatalf("BuildLabel = %q, want fixture-build", data.BuildLabel)
	}
}
