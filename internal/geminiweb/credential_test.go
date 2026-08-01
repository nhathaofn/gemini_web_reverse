package geminiweb

import (
	"crypto/sha1"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestParseCredentialNormalizesFullCookieAndJSONFields(t *testing.T) {
	credential, err := ParseCredential([]byte(`{
		"cookie":"SID=session; SAPISID=sapisid-value",
		"secure_1psid":"__Secure-1PSID=psid-value",
		"secure_1psidts":"psidts-value",
		"auth_user":"1",
		"proxy":"https://proxy.example.test:8443"
	}`))
	if err != nil {
		t.Fatalf("ParseCredential() error = %v", err)
	}
	for _, expected := range []string{
		"SAPISID=sapisid-value",
		"SID=session",
		"__Secure-1PSID=psid-value",
		"__Secure-1PSIDTS=psidts-value",
	} {
		if !strings.Contains(credential.cookieHeaderValue(), expected) {
			t.Fatalf("normalized cookie header does not contain %q", expected)
		}
	}
	if got, want := credential.sapisidValue(), "sapisid-value"; got != want {
		t.Fatalf("sapisidValue() = %q, want %q", got, want)
	}
	if got, want := credential.authUserValue(), "1"; got != want {
		t.Fatalf("authUserValue() = %q, want %q", got, want)
	}
}

func TestParseCredentialAcceptsPartialCookieAndRejectsConflicts(t *testing.T) {
	credential, err := ParseCredential([]byte("__Secure-1PSID=only-one"))
	if err != nil {
		t.Fatalf("ParseCredential() error = %v", err)
	}
	if got, want := credential.secure1PSIDValue(), "only-one"; got != want {
		t.Fatalf("secure1PSIDValue() = %q, want %q", got, want)
	}

	_, err = ParseCredential([]byte(`{"cookie":"SAPISID=one","sapisid":"two"}`))
	if err == nil {
		t.Fatal("ParseCredential() error = nil, want conflict")
	}
	if strings.Contains(err.Error(), "one") || strings.Contains(err.Error(), "two") {
		t.Fatalf("credential error leaked secret-like content: %v", err)
	}
}

func TestParseCredentialRejectsMalformedAndUnsafeValues(t *testing.T) {
	for _, data := range [][]byte{
		[]byte("not-a-cookie"),
		[]byte(`{"cookie":"SID=value\r\nInjected=yes"}`),
		[]byte(`{"auth_user":"one","cookie":"SID=value"}`),
		[]byte(`{"proxy":"ftp://proxy.example.test","cookie":"SID=value"}`),
	} {
		if _, err := ParseCredential(data); err == nil {
			t.Fatalf("ParseCredential(%q) error = nil, want error", data)
		}
	}
}

func TestMakeSAPISIDHashMatchesProtocolShape(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	got, err := MakeSAPISIDHash("sapisid-value", now)
	if err != nil {
		t.Fatalf("MakeSAPISIDHash() error = %v", err)
	}
	digest := sha1.Sum([]byte("1700000000 sapisid-value https://gemini.google.com"))
	want := fmt.Sprintf("SAPISIDHASH 1700000000_%x", digest)
	if got != want {
		t.Fatalf("MakeSAPISIDHash() = %q, want %q", got, want)
	}
}

func TestCredentialStoreReloadsAtomicallyAndRetainsOldSnapshotOnFailure(t *testing.T) {
	directory := t.TempDir()
	credentialPath := filepath.Join(directory, "credential.json")
	writeCredentialFile(t, credentialPath, `{"cookie":"SID=first-value"}`)

	store, err := NewCredentialStore(credentialPath, CredentialStoreOptions{
		Now: func() time.Time { return time.Unix(1_700_000_000, 0) },
	})
	if err != nil {
		t.Fatalf("NewCredentialStore() error = %v", err)
	}
	first, err := store.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if strings.Contains(first.Version(), "first-value") {
		t.Fatalf("snapshot version leaked credential value: %q", first.Version())
	}

	writeCredentialFile(t, credentialPath, `{"cookie":"SID=second-value-and-different-size"}`)
	second, changed, err := store.ReloadIfChanged()
	if err != nil {
		t.Fatalf("ReloadIfChanged() error = %v", err)
	}
	if !changed || second == first {
		t.Fatal("ReloadIfChanged() did not publish a distinct snapshot")
	}
	if strings.Contains(first.credentialValue().cookieHeaderValue(), "second-value") {
		t.Fatal("old snapshot was mutated by reload")
	}

	writeCredentialFile(t, credentialPath, `{"cookie":`)
	if _, changed, err := store.ReloadIfChanged(); err == nil || changed {
		t.Fatalf("ReloadIfChanged() = changed %v, error %v; want unchanged error", changed, err)
	}
	current, ok := store.Snapshot()
	if !ok || current != second {
		t.Fatal("failed reload replaced the last valid snapshot")
	}
}

func TestCredentialStoreTemporaryPublishIsInMemoryOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "not-created.json")
	store, err := NewCredentialStore(path, CredentialStoreOptions{})
	if err != nil {
		t.Fatal(err)
	}
	previous, err := store.PublishTemporary([]byte(`{"cookie":"SID=temporary"}`))
	if err != nil {
		t.Fatalf("PublishTemporary() error = %v", err)
	}
	if previous != nil {
		t.Fatal("PublishTemporary() previous snapshot = non-nil, want nil")
	}
	snapshot, ok := store.Snapshot()
	if !ok || snapshot.Version() == "" {
		t.Fatal("temporary snapshot was not published")
	}
	current, changed, err := store.ReloadIfChanged()
	if err != nil || changed || current != snapshot {
		t.Fatalf("ReloadIfChanged() changed temporary snapshot: current=%p changed=%v err=%v", current, changed, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("temporary publish touched source path: stat error = %v", err)
	}
	store.Clear()
	if _, ok := store.Snapshot(); ok {
		t.Fatal("Clear() retained temporary snapshot")
	}
}

func TestCredentialStorePermissionPolicy(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not expose POSIX secret modes through os.FileMode")
	}
	directory := t.TempDir()
	if err := os.Chmod(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	credentialPath := filepath.Join(directory, "credential.json")
	writeCredentialFile(t, credentialPath, `{"cookie":"SID=value"}`)
	if err := os.Chmod(credentialPath, 0o644); err != nil {
		t.Fatal(err)
	}

	strict, err := NewCredentialStore(credentialPath, CredentialStoreOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := strict.Load(); err == nil {
		t.Fatal("strict store accepted unsafe credential file mode")
	}

	warned := false
	warn, err := NewCredentialStore(credentialPath, CredentialStoreOptions{
		PermissionPolicy: CredentialPermissionsWarn,
		OnWarning:        func(error) { warned = true },
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := warn.Load(); err != nil {
		t.Fatalf("warn policy Load() error = %v", err)
	}
	if !warned {
		t.Fatal("warn policy did not report unsafe mode")
	}
}

func writeCredentialFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(path, 0o600); err != nil {
			t.Fatalf("Chmod() error = %v", err)
		}
	}
}
