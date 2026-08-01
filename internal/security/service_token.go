package security

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"os"
	"strings"
)

const maxServiceTokenBytes = 4096

// ServiceToken is an opaque service-authentication secret represented only by
// a SHA-256 digest. It is deliberately separate from Gemini Web credentials:
// it authenticates a backend to this internal runtime and is never forwarded
// upstream.
type ServiceToken struct {
	digest [sha256.Size]byte
}

// ServiceTokenError identifies a token-loading failure without exposing a
// token, file content, or filesystem path.
type ServiceTokenError struct {
	Code string
}

func (e *ServiceTokenError) Error() string {
	if e == nil || e.Code == "" {
		return "runtime service token rejected"
	}
	return "runtime service token rejected: " + e.Code
}

const (
	ServiceTokenFileMissing = "file_missing"
	ServiceTokenUnreadable  = "file_unreadable"
	ServiceTokenEmpty       = "empty"
	ServiceTokenInvalid     = "invalid"
)

// LoadServiceTokenFile loads one operator-provisioned service token and
// immediately retains only its digest. A trailing newline from a mounted
// secret is accepted; whitespace inside a token is not.
func LoadServiceTokenFile(path string) (*ServiceToken, error) {
	if strings.TrimSpace(path) == "" {
		return nil, &ServiceTokenError{Code: ServiceTokenFileMissing}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, &ServiceTokenError{Code: ServiceTokenUnreadable}
	}
	defer clear(data)
	return NewServiceToken(data)
}

// NewServiceToken validates opaque bearer-token material and retains only a
// digest. It accepts bytes so callers do not need to create a long-lived
// plaintext string merely to configure authentication.
func NewServiceToken(raw []byte) (*ServiceToken, error) {
	value := bytes.TrimSpace(raw)
	if len(value) == 0 {
		return nil, &ServiceTokenError{Code: ServiceTokenEmpty}
	}
	if len(value) > maxServiceTokenBytes || !validServiceTokenBytes(value) {
		return nil, &ServiceTokenError{Code: ServiceTokenInvalid}
	}
	digest := sha256.Sum256(value)
	return &ServiceToken{digest: digest}, nil
}

func validServiceTokenBytes(value []byte) bool {
	for _, character := range value {
		if character < 0x21 || character > 0x7e {
			return false
		}
	}
	return true
}

// Matches compares a presented bearer token in constant time. It returns
// false for nil tokens and never reveals which byte differed.
func (t *ServiceToken) Matches(presented string) bool {
	if t == nil {
		return false
	}
	candidate := sha256.Sum256([]byte(presented))
	return subtle.ConstantTimeCompare(t.digest[:], candidate[:]) == 1
}

// Same reports whether two configured tokens are identical without exposing
// either secret. It is used to enforce separate inference and admin secrets.
func (t *ServiceToken) Same(other *ServiceToken) bool {
	if t == nil || other == nil {
		return false
	}
	return subtle.ConstantTimeCompare(t.digest[:], other.digest[:]) == 1
}

func (*ServiceToken) String() string { return "ServiceToken{redacted}" }

func (*ServiceToken) GoString() string { return "security.ServiceToken{redacted}" }
