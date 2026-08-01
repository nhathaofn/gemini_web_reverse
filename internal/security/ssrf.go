package security

import (
	"net/url"
	"strings"
)

// URLPolicyError is safe for a canonical error mapper: it describes the
// rejected class, never the supplied URL.
type URLPolicyError struct {
	Reason string
}

func (e *URLPolicyError) Error() string {
	if e == nil || e.Reason == "" {
		return "URL violates the fixed reverse host policy"
	}
	return "URL violates the fixed reverse host policy: " + e.Reason
}

func urlPolicyError(reason string) error {
	return &URLPolicyError{Reason: reason}
}

// ValidateHTTPSURLForHosts accepts only an absolute HTTPS URL without a
// port, user info, or fragment and whose normalized hostname is an exact
// member of allowedHosts. Exact matching intentionally blocks suffix and
// lookalike domains before any credential-bearing request is built.
func ValidateHTTPSURLForHosts(rawURL string, allowedHosts map[string]struct{}) (*url.URL, error) {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || parsed == nil {
		return nil, urlPolicyError("malformed")
	}
	if parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil || parsed.Port() != "" || parsed.Fragment != "" {
		return nil, urlPolicyError("requires trusted HTTPS origin")
	}
	host := strings.ToLower(strings.TrimSuffix(parsed.Hostname(), "."))
	if host == "" {
		return nil, urlPolicyError("host is missing")
	}
	if _, found := allowedHosts[host]; !found {
		return nil, urlPolicyError("host is not allowed")
	}
	if parsed.RawPath != "" && !strings.HasPrefix(parsed.RawPath, "/") {
		return nil, urlPolicyError("path is malformed")
	}
	return parsed, nil
}

// ResolveTrustedRedirect resolves one HTTP Location relative to a previously
// trusted URL, then re-applies the same exact host policy before the caller
// can send credentials to the next hop.
func ResolveTrustedRedirect(previous *url.URL, location string, allowedHosts map[string]struct{}) (*url.URL, error) {
	if previous == nil {
		return nil, urlPolicyError("redirect origin is missing")
	}
	reference, err := url.Parse(strings.TrimSpace(location))
	if err != nil || reference == nil {
		return nil, urlPolicyError("redirect location is malformed")
	}
	if strings.TrimSpace(location) == "" {
		return nil, urlPolicyError("redirect location is missing")
	}
	return ValidateHTTPSURLForHosts(previous.ResolveReference(reference).String(), allowedHosts)
}
