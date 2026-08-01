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
	"time"

	"gemini-web-runtime/internal/domain"
)

func TestSessionManagerPublishesAtomicBootstrapSnapshotAndSignalsReady(t *testing.T) {
	store := testCredentialStore(t, `{"cookie":"SID=test-session"}`)
	client, err := NewClient(ClientConfig{
		AccountID: "primary",
		RoundTripper: roundTripperFunc(func(request *http.Request) (*http.Response, error) {
			return bootstrapResponse(request), nil
		}),
	}, store)
	if err != nil {
		t.Fatal(err)
	}
	ready := false
	refreshResults := make([]bool, 0, 1)
	var discovered []domain.ModelRecord
	manager, err := NewSessionManager(client, SessionManagerConfig{
		AccountID:           "primary",
		TTL:                 time.Hour,
		RefreshBeforeExpiry: time.Minute,
		Now:                 func() time.Time { return time.Unix(1_700_000_000, 0) },
		Hooks: SessionHooks{
			OnModels: func(accountID string, records []domain.ModelRecord) {
				if accountID != "primary" {
					t.Fatalf("OnModels account ID = %q, want primary", accountID)
				}
				discovered = append([]domain.ModelRecord(nil), records...)
			},
			OnReady:         func() { ready = true },
			OnRefreshResult: func(success bool) { refreshResults = append(refreshResults, success) },
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.Refresh(context.Background()); err != nil {
		t.Fatalf("Refresh() error = %v", err)
	}
	snapshot, found := manager.Snapshot()
	if !found || snapshot.AccountID() != "primary" || snapshot.buildLabelValue() != "fixture-build" {
		t.Fatal("Refresh() did not publish the bootstrap snapshot")
	}
	if !ready {
		t.Fatal("Refresh() did not invoke ready hook")
	}
	if len(refreshResults) != 1 || !refreshResults[0] {
		t.Fatalf("refresh metric hook = %v, want [true]", refreshResults)
	}
	if len(snapshot.Models()) != 1 || snapshot.Models()[0].ID != "gemini-fixture" {
		t.Fatal("bootstrap model metadata was not carried into session snapshot")
	}
	if len(discovered) != 1 || discovered[0].ID != "gemini-fixture" {
		t.Fatal("Refresh() did not publish secret-free discovery records")
	}
}

func TestSessionManagerAppliesEmergencyBuildLabelOverrideOnlyToPrivateSnapshot(t *testing.T) {
	store := testCredentialStore(t, `{"cookie":"SID=test-session"}`)
	client, err := NewClient(ClientConfig{
		AccountID: "primary",
		RoundTripper: roundTripperFunc(func(request *http.Request) (*http.Response, error) {
			return bootstrapResponse(request), nil
		}),
	}, store)
	if err != nil {
		t.Fatal(err)
	}
	manager, err := NewSessionManager(client, SessionManagerConfig{
		AccountID:          "primary",
		BuildLabelOverride: "operator-emergency-build",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.Refresh(context.Background()); err != nil {
		t.Fatalf("Refresh() error = %v", err)
	}
	snapshot, found := manager.Snapshot()
	if !found || snapshot.buildLabelValue() != "operator-emergency-build" {
		t.Fatalf("private session build label = %#v", snapshot)
	}
	if snapshot.String() != "SessionSnapshot{redacted}" || snapshot.GoString() != "geminiweb.SessionSnapshot{redacted}" {
		t.Fatalf("snapshot string methods exposed private state: %q / %q", snapshot.String(), snapshot.GoString())
	}
}

func TestSessionManagerMarksProtocolFailureUnhealthyWithoutRotation(t *testing.T) {
	store := testCredentialStore(t, `{"cookie":"SID=test-session"}`)
	client, err := NewClient(ClientConfig{
		AccountID: "primary",
		RoundTripper: roundTripperFunc(func(request *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(`{"SNlM0e":"fixture-xsrf"}`)),
				Header:     make(http.Header),
				Request:    request,
			}, nil
		}),
	}, store)
	if err != nil {
		t.Fatal(err)
	}
	var states []domain.ErrorCode
	refreshResults := make([]bool, 0, 1)
	manager, err := NewSessionManager(client, SessionManagerConfig{
		AccountID: "primary",
		Hooks: SessionHooks{
			OnDegraded:      func(code domain.ErrorCode) { states = append(states, code) },
			OnUnhealthy:     func(code domain.ErrorCode) { states = append(states, code) },
			OnRefreshResult: func(success bool) { refreshResults = append(refreshResults, success) },
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.Refresh(context.Background()); err == nil {
		t.Fatal("Refresh() error = nil, want protocol failure")
	}
	if len(states) != 2 || states[0] != domain.ErrorUpstreamProtocolChanged || states[1] != domain.ErrorUpstreamProtocolChanged {
		t.Fatalf("health transitions = %v, want degraded/unhealthy protocol error", states)
	}
	if len(refreshResults) != 1 || refreshResults[0] {
		t.Fatalf("refresh metric hook = %v, want [false]", refreshResults)
	}
}

func TestSessionManagerCloseIsIdempotent(t *testing.T) {
	store := testCredentialStore(t, `{"cookie":"SID=test-session"}`)
	client, err := NewClient(ClientConfig{
		AccountID: "primary",
		RoundTripper: roundTripperFunc(func(request *http.Request) (*http.Response, error) {
			return bootstrapResponse(request), nil
		}),
	}, store)
	if err != nil {
		t.Fatal(err)
	}
	manager, err := NewSessionManager(client, SessionManagerConfig{
		AccountID:           "primary",
		TTL:                 time.Hour,
		RefreshBeforeExpiry: time.Minute,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	manager.Close()
	manager.Close()
}

func bootstrapResponse(request *http.Request) *http.Response {
	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(`{"SNlM0e":"fixture-xsrf","cfb2h":"fixture-build","FdrFJe":"fixture-session","qKIAYe":"fixture-push","TuX5cc":"en","models":["gemini-fixture"]}`)),
		Header:     make(http.Header),
		Request:    request,
	}
}

func testCredentialStore(t *testing.T, content string) *CredentialStore {
	t.Helper()
	directory := t.TempDir()
	path := filepath.Join(directory, "credential.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(directory, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	store, err := NewCredentialStore(path, CredentialStoreOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return store
}
