// Package geminiweb owns all Gemini Web private-protocol credentials and
// upstream-specific state. No other package may inspect credential material.
package geminiweb

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"sort"
	"strings"
	"time"
)

const (
	cookieSAPISID       = "SAPISID"
	cookieSecure1PSID   = "__Secure-1PSID"
	cookieSecure1PSIDTS = "__Secure-1PSIDTS"
)

// Credential is deliberately opaque outside this package. Accessors are
// limited to reverse-transport needs so a caller cannot accidentally marshal
// a credential into a canonical DTO, log field, or metric label.
type Credential struct {
	cookieHeader  string
	sapisid       string
	secure1PSID   string
	secure1PSIDTS string
	authUser      string
	proxy         string
}

// The following accessors intentionally remain package-private. Only
// geminiweb transport/session code may materialize secret values into upstream
// headers; other packages can retain a snapshot but cannot inspect it.
func (c Credential) cookieHeaderValue() string { return c.cookieHeader }

func (c Credential) sapisidValue() string { return c.sapisid }

func (c Credential) secure1PSIDValue() string { return c.secure1PSID }

func (c Credential) secure1PSIDTSValue() string { return c.secure1PSIDTS }

func (c Credential) authUserValue() string { return c.authUser }

func (c Credential) proxyValue() string { return c.proxy }

func (c Credential) hasCookie() bool { return c.cookieHeader != "" }

// String prevents ordinary formatting from exposing credential contents.
func (Credential) String() string { return "Credential{redacted}" }

// GoString also protects %#v formatting in diagnostics.
func (Credential) GoString() string { return "geminiweb.Credential{redacted}" }

// CredentialSnapshot is immutable after construction. Existing requests can
// retain a snapshot while a file reload atomically publishes a newer one.
type CredentialSnapshot struct {
	credential    Credential
	version       string
	loadedAt      time.Time
	sourceModTime time.Time
	sourceSize    int64
	temporary     bool
}

func (s CredentialSnapshot) credentialValue() Credential { return s.credential }

// Version is a SHA-256 fingerprint of canonical credential material. It never
// includes plaintext cookie or token material.
func (s CredentialSnapshot) Version() string { return s.version }

func (s CredentialSnapshot) LoadedAt() time.Time { return s.loadedAt }

func (s CredentialSnapshot) SourceModTime() time.Time { return s.sourceModTime }

func (s CredentialSnapshot) SourceSize() int64 { return s.sourceSize }

func (CredentialSnapshot) String() string { return "CredentialSnapshot{redacted}" }

func (CredentialSnapshot) GoString() string {
	return "geminiweb.CredentialSnapshot{redacted}"
}

// CredentialError is intentionally value-free: a malformed credential must
// not echo secret content through a caller's error path.
type CredentialError struct {
	Code string
}

func (e *CredentialError) Error() string {
	return "gemini web credential rejected: " + e.Code
}

const (
	CredentialMalformed       = "malformed"
	CredentialMissingMaterial = "missing_material"
	CredentialConflict        = "conflicting_values"
	CredentialInvalidAuthUser = "invalid_auth_user"
	CredentialInvalidProxy    = "invalid_proxy"
)

// ParseCredential accepts either the documented JSON secret schema or a full
// raw Cookie header value. JSON decoding is strict so misspelled secret fields
// cannot silently leave an account unauthenticated.
func ParseCredential(data []byte) (Credential, error) {
	data = bytes.TrimSpace(data)
	if len(data) == 0 {
		return Credential{}, &CredentialError{Code: CredentialMissingMaterial}
	}
	if data[0] != '{' {
		return credentialFromValues(string(data), "", "", "", "", "")
	}

	var raw credentialFile
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&raw); err != nil {
		return Credential{}, &CredentialError{Code: CredentialMalformed}
	}
	if err := ensureSingleCredentialJSONValue(decoder); err != nil {
		return Credential{}, &CredentialError{Code: CredentialMalformed}
	}

	secure1PSID, err := mergeAliases(raw.Secure1PSID, raw.LegacySecure1PSID)
	if err != nil {
		return Credential{}, err
	}
	secure1PSIDTS, err := mergeAliases(raw.Secure1PSIDTS, raw.LegacySecure1PSIDTS)
	if err != nil {
		return Credential{}, err
	}
	return credentialFromValues(
		raw.Cookie,
		raw.SAPISID,
		secure1PSID,
		secure1PSIDTS,
		raw.AuthUser,
		raw.Proxy,
	)
}

type credentialFile struct {
	Cookie              string `json:"cookie"`
	SAPISID             string `json:"sapisid"`
	Secure1PSID         string `json:"secure_1psid"`
	Secure1PSIDTS       string `json:"secure_1psidts"`
	LegacySecure1PSID   string `json:"__Secure-1PSID"`
	LegacySecure1PSIDTS string `json:"__Secure-1PSIDTS"`
	AuthUser            string `json:"auth_user"`
	Proxy               string `json:"proxy"`
}

func ensureSingleCredentialJSONValue(decoder *json.Decoder) error {
	var extra any
	err := decoder.Decode(&extra)
	if err == nil {
		return fmt.Errorf("multiple values")
	}
	if err == io.EOF {
		return nil
	}
	return err
}

func mergeAliases(values ...string) (string, error) {
	var selected string
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if selected != "" && selected != value {
			return "", &CredentialError{Code: CredentialConflict}
		}
		selected = value
	}
	return selected, nil
}

func credentialFromValues(cookieHeader, rawSAPISID, rawSecure1PSID, rawSecure1PSIDTS, rawAuthUser, rawProxy string) (Credential, error) {
	pairs, err := parseCookieHeader(cookieHeader)
	if err != nil {
		return Credential{}, err
	}

	if err := mergeNamedCookie(pairs, cookieSAPISID, rawSAPISID); err != nil {
		return Credential{}, err
	}
	if err := mergeNamedCookie(pairs, cookieSecure1PSID, rawSecure1PSID); err != nil {
		return Credential{}, err
	}
	if err := mergeNamedCookie(pairs, cookieSecure1PSIDTS, rawSecure1PSIDTS); err != nil {
		return Credential{}, err
	}
	if len(pairs) == 0 {
		return Credential{}, &CredentialError{Code: CredentialMissingMaterial}
	}

	authUser, err := normalizeAuthUser(rawAuthUser)
	if err != nil {
		return Credential{}, err
	}
	proxy, err := normalizeProxy(rawProxy)
	if err != nil {
		return Credential{}, err
	}

	return Credential{
		cookieHeader:  canonicalCookieHeader(pairs),
		sapisid:       pairs[cookieSAPISID],
		secure1PSID:   pairs[cookieSecure1PSID],
		secure1PSIDTS: pairs[cookieSecure1PSIDTS],
		authUser:      authUser,
		proxy:         proxy,
	}, nil
}

func parseCookieHeader(raw string) (map[string]string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return map[string]string{}, nil
	}
	raw = trimCredentialQuotes(strings.TrimSuffix(raw, ";"))
	if raw == "" {
		return map[string]string{}, nil
	}

	pairs := make(map[string]string)
	for _, segment := range strings.Split(raw, ";") {
		segment = strings.TrimSpace(segment)
		if segment == "" {
			continue
		}
		name, value, found := strings.Cut(segment, "=")
		if !found {
			return nil, &CredentialError{Code: CredentialMalformed}
		}
		name = strings.TrimSpace(name)
		value = trimCredentialQuotes(strings.TrimSpace(value))
		if !isValidCookieName(name) || !isValidCookieValue(value) {
			return nil, &CredentialError{Code: CredentialMalformed}
		}
		if _, exists := pairs[name]; exists {
			return nil, &CredentialError{Code: CredentialConflict}
		}
		pairs[name] = value
	}
	return pairs, nil
}

func mergeNamedCookie(pairs map[string]string, name, rawValue string) error {
	rawValue = strings.TrimSpace(rawValue)
	if rawValue == "" {
		return nil
	}
	value := trimCredentialQuotes(strings.TrimSuffix(rawValue, ";"))
	if strings.HasPrefix(value, name+"=") {
		value = strings.TrimPrefix(value, name+"=")
	}
	value = trimCredentialQuotes(strings.TrimSpace(value))
	if !isValidCookieValue(value) {
		return &CredentialError{Code: CredentialMalformed}
	}
	if existing, exists := pairs[name]; exists && existing != value {
		return &CredentialError{Code: CredentialConflict}
	}
	pairs[name] = value
	return nil
}

func canonicalCookieHeader(pairs map[string]string) string {
	names := make([]string, 0, len(pairs))
	for name := range pairs {
		names = append(names, name)
	}
	sort.Strings(names)
	parts := make([]string, 0, len(names))
	for _, name := range names {
		parts = append(parts, name+"="+pairs[name])
	}
	return strings.Join(parts, "; ")
}

func normalizeAuthUser(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	for _, char := range value {
		if char < '0' || char > '9' {
			return "", &CredentialError{Code: CredentialInvalidAuthUser}
		}
	}
	return value, nil
}

func normalizeProxy(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", nil
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Fragment != "" {
		return "", &CredentialError{Code: CredentialInvalidProxy}
	}
	return parsed.String(), nil
}

func trimCredentialQuotes(value string) string {
	value = strings.TrimSpace(value)
	if len(value) >= 2 && ((value[0] == '"' && value[len(value)-1] == '"') || (value[0] == '\'' && value[len(value)-1] == '\'')) {
		return value[1 : len(value)-1]
	}
	return value
}

func isValidCookieName(value string) bool {
	if value == "" {
		return false
	}
	for index := 0; index < len(value); index++ {
		char := value[index]
		if !((char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9') || strings.ContainsRune("!#$%&'*+-.^_`|~", rune(char))) {
			return false
		}
	}
	return true
}

func isValidCookieValue(value string) bool {
	if value == "" {
		return false
	}
	for index := 0; index < len(value); index++ {
		char := value[index]
		if char < 0x21 || char > 0x7e || char == ';' || char == ',' {
			return false
		}
	}
	return true
}

func credentialVersion(credential Credential) string {
	material := strings.Join([]string{
		"gemini-web-runtime/credential/v1",
		credential.cookieHeader,
		credential.sapisid,
		credential.authUser,
		credential.proxy,
	}, "\x00")
	digest := sha256.Sum256([]byte(material))
	return "sha256:" + hex.EncodeToString(digest[:])
}
