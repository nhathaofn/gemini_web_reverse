package security

import (
	"net/url"
	"strings"
)

// GeneratedMediaSource is a stable, non-secret indication of where the
// runtime retrieved a canonical media payload. The original private URL is
// deliberately not exposed in the canonical response/event.
const GeneratedMediaSource = "gemini_web_reverse"

var trustedGeneratedMediaHosts = map[string]struct{}{
	"gemini.google.com":                {},
	"lh3.googleusercontent.com":        {},
	"work.fife.usercontent.google.com": {},
}

// IsTrustedGeneratedMediaHost uses exact normalized host matching rather than
// a suffix rule, so a lookalike such as googleusercontent.com.evil.example is
// never considered safe.
func IsTrustedGeneratedMediaHost(host string) bool {
	normalized := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	_, found := trustedGeneratedMediaHosts[normalized]
	return found
}

func ValidateGeneratedMediaURL(rawURL string) (*url.URL, error) {
	return ValidateHTTPSURLForHosts(rawURL, trustedGeneratedMediaHosts)
}

func ResolveGeneratedMediaRedirect(previous *url.URL, location string) (*url.URL, error) {
	return ResolveTrustedRedirect(previous, location, trustedGeneratedMediaHosts)
}
