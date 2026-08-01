package geminiweb

import (
	"os"
	"path/filepath"
	"testing"
)

// projectRoot is shared by sanitized fixture tests in this package. It does
// not inspect or copy credential fixtures.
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
