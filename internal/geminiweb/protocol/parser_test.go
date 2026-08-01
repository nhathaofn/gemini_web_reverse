package protocol

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestParseBootstrapExtractsDynamicFieldsAndSortedModels(t *testing.T) {
	body := loadBootstrapFixture(t, "complete.html")
	data, err := ParseBootstrap(body)
	if err != nil {
		t.Fatalf("ParseBootstrap() error = %v", err)
	}
	if got, want := data.BuildLabel, "fixture-build-label"; got != want {
		t.Fatalf("BuildLabel = %q, want %q", got, want)
	}
	if got, want := data.SessionID, "fixture-session"; got != want {
		t.Fatalf("SessionID = %q, want %q", got, want)
	}
	if got, want := data.PushID, "fixture-push"; got != want {
		t.Fatalf("PushID = %q, want %q", got, want)
	}
	if got, want := data.Language, "vi"; got != want {
		t.Fatalf("Language = %q, want %q", got, want)
	}
	wantModels := []string{"gemini-fixture-fast", "gemini-fixture-thinking"}
	if !reflect.DeepEqual(data.ModelIDs, wantModels) {
		t.Fatalf("ModelIDs = %v, want %v", data.ModelIDs, wantModels)
	}
}

func TestParseBootstrapRejectsMissingRequiredFields(t *testing.T) {
	_, err := ParseBootstrap(loadBootstrapFixture(t, "missing-xsrf.html"))
	var parseErr *BootstrapParseError
	if !errors.As(err, &parseErr) || parseErr.Field != "SNlM0e" {
		t.Fatalf("ParseBootstrap() error = %v, want SNlM0e parse error", err)
	}
}

func TestParseBootstrapSupportsArrayFieldForm(t *testing.T) {
	data, err := ParseBootstrap([]byte(`[["SNlM0e","fixture-xsrf"],["cfb2h","fixture-build"],["FdrFJe","fixture-session"]]`))
	if err != nil {
		t.Fatalf("ParseBootstrap() error = %v", err)
	}
	if got, want := data.XSRFToken, "fixture-xsrf"; got != want {
		t.Fatalf("XSRFToken = %q, want %q", got, want)
	}
}

func loadBootstrapFixture(t *testing.T, name string) []byte {
	t.Helper()
	root := projectRoot(t)
	body, err := os.ReadFile(filepath.Join(root, "fixtures", "bootstrap", name))
	if err != nil {
		t.Fatalf("ReadFile(%q) error = %v", name, err)
	}
	return body
}

func projectRoot(t *testing.T) string {
	t.Helper()
	current, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(current, "go.mod")); err == nil {
			return current
		}
		parent := filepath.Dir(current)
		if parent == current {
			t.Fatal("project root not found")
		}
		current = parent
	}
}
