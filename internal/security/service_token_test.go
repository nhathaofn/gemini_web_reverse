package security

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestServiceTokenMatchesOnlyExactBearerValue(t *testing.T) {
	token, err := NewServiceToken([]byte("inference-token-value"))
	if err != nil {
		t.Fatal(err)
	}
	if !token.Matches("inference-token-value") {
		t.Fatal("exact token did not match")
	}
	if token.Matches("inference-token-value-other") || token.Matches("") {
		t.Fatal("different token unexpectedly matched")
	}
	if got := fmt.Sprint(token); strings.Contains(got, "inference-token-value") {
		t.Fatalf("token String leaked material: %q", got)
	}
}

func TestServiceTokenRejectsEmptyWhitespaceAndControlMaterial(t *testing.T) {
	for _, raw := range [][]byte{
		nil,
		[]byte(" \r\n\t "),
		[]byte("token value"),
		[]byte("token\x00value"),
		[]byte(strings.Repeat("a", maxServiceTokenBytes+1)),
	} {
		if _, err := NewServiceToken(raw); err == nil {
			t.Fatalf("NewServiceToken(%q) unexpectedly succeeded", raw)
		}
	}
}

func TestLoadServiceTokenFileTrimsMountedSecretNewlineWithoutLeakingIt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "service-token")
	if err := os.WriteFile(path, []byte("mounted-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	token, err := LoadServiceTokenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !token.Matches("mounted-token") {
		t.Fatal("mounted token did not match")
	}
}

func TestLoadServiceTokenFileUsesSafeErrors(t *testing.T) {
	_, err := LoadServiceTokenFile("")
	var tokenErr *ServiceTokenError
	if !errors.As(err, &tokenErr) || tokenErr.Code != ServiceTokenFileMissing {
		t.Fatalf("empty path error = %v", err)
	}

	_, err = LoadServiceTokenFile(filepath.Join(t.TempDir(), "not-present"))
	if !errors.As(err, &tokenErr) || tokenErr.Code != ServiceTokenUnreadable {
		t.Fatalf("missing file error = %v", err)
	}
}
