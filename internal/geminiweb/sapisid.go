package geminiweb

import (
	"crypto/sha1" // #nosec G505 -- Gemini Web private protocol requires SHA-1 SAPISIDHASH.
	"fmt"
	"strconv"
	"strings"
	"time"
)

const geminiWebOrigin = "https://gemini.google.com"

// MakeSAPISIDHash creates the short-lived authorization value required by the
// Gemini Web private protocol when an account has SAPISID material. The secret
// is never retained in the returned value's caller-facing logs or DTOs.
func MakeSAPISIDHash(sapisid string, now time.Time) (string, error) {
	sapisid = strings.TrimSpace(sapisid)
	if sapisid == "" {
		return "", &CredentialError{Code: CredentialMissingMaterial}
	}
	timestamp := now.Unix()
	payload := strconv.FormatInt(timestamp, 10) + " " + sapisid + " " + geminiWebOrigin
	digest := sha1.Sum([]byte(payload))
	return fmt.Sprintf("SAPISIDHASH %d_%x", timestamp, digest), nil
}
