package app

import (
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"gemini-web-runtime/internal/config"
	"gemini-web-runtime/internal/security"
)

func TestModuleWiresConfiguredReverseAccountsWithoutMakingThemReady(t *testing.T) {
	directory := t.TempDir()
	credentialFile := filepath.Join(directory, "credential.json")
	if err := os.WriteFile(credentialFile, []byte(`{"cookie":"SID=not-a-real-secret"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(directory, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(credentialFile, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cfg := config.Default()
	cfg.Accounts = []config.AccountConfig{{
		ID:             "primary",
		Enabled:        true,
		CredentialFile: credentialFile,
		MaxConcurrency: 1,
	}}
	module, err := New(cfg, log.New(os.Stderr, "", 0))
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	account, found := module.AccountPool().Get("primary")
	if !found {
		t.Fatal("configured account was not added to pool")
	}
	if got := string(account.Health().Status); got != "initializing" {
		t.Fatalf("credential-only account status = %q, want initializing until session bootstrap", got)
	}
	if _, found := module.CredentialSnapshot("primary"); found {
		t.Fatal("New() must not read a credential or make a network request")
	}
	if accountIDs := module.ModelRegistry().AccountIDs(); len(accountIDs) != 1 || accountIDs[0] != "primary" {
		t.Fatalf("model registry accounts = %v, want [primary]", accountIDs)
	}
	if module.ModelResolver() == nil {
		t.Fatal("New() did not wire the fixed reverse-model resolver")
	}
	if module.RuntimeService() == nil {
		t.Fatal("New() did not wire the fixed Gemini Web reverse runtime service")
	}
	if module.Metrics() == nil {
		t.Fatal("New() did not wire the fixed safe metric aggregate")
	}
}

func TestModuleCanDisableInProcessMetricsWithoutAddingAnEndpoint(t *testing.T) {
	cfg := config.Default()
	cfg.Observability.MetricsEnabled = false
	module, err := New(cfg, log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	if module.Metrics() != nil {
		t.Fatal("disabled metrics unexpectedly created an aggregate")
	}
}

func TestModuleWiresRuntimeInstanceIDIntoSafeOperationalLogs(t *testing.T) {
	cfg := config.Default()
	cfg.Runtime.InstanceID = "gwr-module-test"
	var output strings.Builder
	module, err := New(cfg, log.New(&output, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := module.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), `"instance_id":"gwr-module-test"`) {
		t.Fatalf("runtime instance id was not attached to safe lifecycle log: %q", output.String())
	}
}

func TestModuleWarnsWhenEmergencyBuildLabelOverrideIsActivatedWithoutLeakingIt(t *testing.T) {
	cfg := config.Default()
	cfg.Reverse.BuildLabelOverride = "operator-emergency-build"
	var output strings.Builder
	if _, err := New(cfg, log.New(&output, "", 0)); err != nil {
		t.Fatalf("New() error = %v", err)
	}
	line := output.String()
	if !strings.Contains(line, `"event":"reverse.build_label_override_active"`) || !strings.Contains(line, `"level":"warn"`) {
		t.Fatalf("override activation warning = %q", line)
	}
	if strings.Contains(line, cfg.Reverse.BuildLabelOverride) {
		t.Fatalf("override value leaked in lifecycle log: %q", line)
	}
}

func TestModuleComposesOnlyAuthenticatedOrExplicitDevelopmentLoopbackServer(t *testing.T) {
	cfg := config.Default()
	cfg.Auth.AllowUnauthenticatedLoopback = true
	module, err := New(cfg, log.New(os.Stderr, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	server, err := module.NewInternalServer()
	if err != nil {
		t.Fatal(err)
	}
	if server == nil || server.Handler() == nil || server.Address() != "127.0.0.1:4982" {
		t.Fatalf("internal server = %#v", server)
	}

	cfg = config.Default()
	cfg.Auth.InferenceTokenFile = filepath.Join(t.TempDir(), "missing-inference-token")
	cfg.Auth.AdminTokenFile = filepath.Join(t.TempDir(), "missing-admin-token")
	module, err = New(cfg, log.New(os.Stderr, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	_, err = module.NewInternalServer()
	var tokenErr *security.ServiceTokenError
	if !errors.As(err, &tokenErr) || strings.Contains(fmt.Sprint(err), cfg.Auth.InferenceTokenFile) {
		t.Fatalf("missing token server error = %v", err)
	}
}
