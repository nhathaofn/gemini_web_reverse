package geminiweb

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"gemini-web-runtime/internal/domain"
	"gemini-web-runtime/internal/geminiweb/protocol"
)

const (
	geminiWebHost       = "gemini.google.com"
	googleAccountsHost  = "accounts.google.com"
	contentPushHost     = "content-push.googleapis.com"
	defaultRequestLimit = 180 * time.Second

	geminiWebUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"
)

// ReverseTransportConfig has no upstream URL or provider field. The concrete
// transport can reach only fixed Gemini Web reverse hosts defined here.
type ReverseTransportConfig struct {
	AccountID      string
	AuthUser       string
	Proxy          string
	RequestTimeout time.Duration
	Now            func() time.Time

	// RoundTripper is an internal test seam. Production keeps it nil and uses a
	// direct HTTPS transport with standard TLS verification.
	RoundTripper http.RoundTripper
}

// ReverseTransport is the only HTTP transport that sends Gemini Web session
// material. It rejects untrusted hosts and never follows redirects
// automatically, preventing cookie propagation outside the allowlist.
type ReverseTransport struct {
	accountID       string
	authUser        string
	configuredProxy string
	requestTimeout  time.Duration
	now             func() time.Time
	roundTripper    http.RoundTripper
}

func NewReverseTransport(config ReverseTransportConfig) (*ReverseTransport, error) {
	if strings.TrimSpace(config.AccountID) == "" {
		return nil, fmt.Errorf("reverse transport account ID is required")
	}
	if err := validateTransportAuthUser(config.AuthUser); err != nil {
		return nil, err
	}
	proxy, err := normalizeTransportProxy(config.Proxy)
	if err != nil {
		return nil, err
	}
	requestTimeout := config.RequestTimeout
	if requestTimeout == 0 {
		requestTimeout = defaultRequestLimit
	}
	if requestTimeout < 0 {
		return nil, fmt.Errorf("reverse request timeout must not be negative")
	}
	now := config.Now
	if now == nil {
		now = time.Now
	}
	return &ReverseTransport{
		accountID:       strings.TrimSpace(config.AccountID),
		authUser:        strings.TrimSpace(config.AuthUser),
		configuredProxy: proxy,
		requestTimeout:  requestTimeout,
		now:             now,
		roundTripper:    config.RoundTripper,
	}, nil
}

// ReverseRequest is private-protocol input. It is not a canonical backend DTO
// and can only carry a URL already validated as a fixed reverse host.
type ReverseRequest struct {
	Method      string
	URL         *url.URL
	Body        io.Reader
	ContentType string
	Headers     http.Header
	AuthUser    string
	Timeout     time.Duration
}

// ReverseTransportError is a secret-free transport failure that the provider
// maps to a canonical RuntimeError. It never copies an upstream response body
// or request headers into its Error string.
type ReverseTransportError struct {
	Code       domain.ErrorCode
	Retryable  bool
	StatusCode int
}

func (e *ReverseTransportError) Error() string {
	return "gemini web reverse transport failed: " + string(e.Code)
}

// Do performs a single direct reverse request using the supplied immutable
// credential snapshot. Retry/refresh/cooldown policy belongs to the provider,
// not the HTTP transport.
func (t *ReverseTransport) Do(ctx context.Context, request ReverseRequest, snapshot *CredentialSnapshot) (*http.Response, error) {
	if snapshot == nil {
		return nil, &ReverseTransportError{Code: domain.ErrorCredentialExpired}
	}
	if err := validateReverseURL(request.URL); err != nil {
		return nil, err
	}
	if err := rejectReservedHeaders(request.Headers); err != nil {
		return nil, err
	}
	authUser, err := t.effectiveAuthUser(request.AuthUser, snapshot.credentialValue())
	if err != nil {
		return nil, err
	}
	proxy, err := t.effectiveProxy(snapshot.credentialValue())
	if err != nil {
		return nil, err
	}

	timeout := request.Timeout
	if timeout == 0 {
		timeout = t.requestTimeout
	}
	if timeout < 0 {
		return nil, fmt.Errorf("reverse request timeout must not be negative")
	}
	requestContext := ctx
	cancel := func() {}
	if timeout > 0 {
		requestContext, cancel = context.WithTimeout(ctx, timeout)
	}

	httpRequest, err := t.buildHTTPRequest(requestContext, request, snapshot.credentialValue(), authUser)
	if err != nil {
		cancel()
		return nil, err
	}
	client, err := t.newHTTPClient(proxy)
	if err != nil {
		cancel()
		return nil, err
	}
	response, err := client.Do(httpRequest)
	if err != nil {
		cancel()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if requestContext.Err() == context.DeadlineExceeded {
			return nil, &ReverseTransportError{Code: domain.ErrorUpstreamTimeout, Retryable: true}
		}
		return nil, &ReverseTransportError{Code: domain.ErrorInternal, Retryable: true}
	}
	if response.StatusCode >= http.StatusMultipleChoices && response.StatusCode < http.StatusBadRequest {
		response.Body.Close()
		cancel()
		return nil, &ReverseTransportError{Code: domain.ErrorUpstreamForbidden, StatusCode: response.StatusCode}
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		response.Body.Close()
		cancel()
		return nil, classifyReverseStatus(response.StatusCode)
	}
	response.Body = &cancelOnCloseReadCloser{ReadCloser: response.Body, cancel: cancel}
	return response, nil
}

type cancelOnCloseReadCloser struct {
	io.ReadCloser
	cancel func()
}

func (r *cancelOnCloseReadCloser) Close() error {
	err := r.ReadCloser.Close()
	r.cancel()
	return err
}

func (t *ReverseTransport) buildHTTPRequest(ctx context.Context, request ReverseRequest, credential Credential, authUser string) (*http.Request, error) {
	httpRequest, err := http.NewRequestWithContext(ctx, request.Method, request.URL.String(), request.Body)
	if err != nil {
		return nil, fmt.Errorf("build Gemini Web reverse request: %w", err)
	}
	copyAllowedHeaders(httpRequest.Header, request.Headers)
	if request.ContentType != "" {
		httpRequest.Header.Set("Content-Type", request.ContentType)
	}
	httpRequest.Header.Set("Origin", geminiWebOrigin)
	httpRequest.Header.Set("Referer", geminiWebAppURL(authUser).String())
	httpRequest.Header.Set("User-Agent", geminiWebUserAgent)
	httpRequest.Header.Set("X-Same-Domain", "1")
	httpRequest.Header.Set("Cookie", credential.cookieHeaderValue())
	if authUser != "" {
		httpRequest.Header.Set("X-Goog-AuthUser", authUser)
	}
	if sapisid := credential.sapisidValue(); sapisid != "" {
		authorization, err := MakeSAPISIDHash(sapisid, t.now())
		if err != nil {
			return nil, err
		}
		httpRequest.Header.Set("Authorization", authorization)
	}
	return httpRequest, nil
}

func (t *ReverseTransport) newHTTPClient(proxy string) (*http.Client, error) {
	if t.roundTripper != nil {
		return &http.Client{
			Transport:     t.roundTripper,
			CheckRedirect: stopReverseRedirect,
		}, nil
	}
	baseTransport, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return nil, fmt.Errorf("default HTTP transport is unavailable")
	}
	transport := baseTransport.Clone()
	// Environment proxies are intentionally not inherited. A proxy is an
	// account-owned reverse configuration and must be explicit.
	transport.Proxy = nil
	if proxy != "" {
		parsed, err := url.Parse(proxy)
		if err != nil {
			return nil, fmt.Errorf("parse account proxy: %w", err)
		}
		transport.Proxy = http.ProxyURL(parsed)
	}
	return &http.Client{
		Transport:     transport,
		CheckRedirect: stopReverseRedirect,
	}, nil
}

func stopReverseRedirect(_ *http.Request, _ []*http.Request) error {
	// Returning ErrUseLastResponse leaves the redirect response available long
	// enough for Do to classify it, without forwarding cookies or authorization.
	return http.ErrUseLastResponse
}

func (t *ReverseTransport) effectiveAuthUser(requestAuthUser string, credential Credential) (string, error) {
	for _, value := range []string{requestAuthUser, t.authUser, credential.authUserValue()} {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if err := validateTransportAuthUser(value); err != nil {
			return "", err
		}
		return value, nil
	}
	return "", nil
}

func (t *ReverseTransport) effectiveProxy(credential Credential) (string, error) {
	if t.configuredProxy != "" {
		return t.configuredProxy, nil
	}
	return normalizeTransportProxy(credential.proxyValue())
}

func validateReverseURL(target *url.URL) error {
	if target == nil || target.Scheme != "https" || target.Host == "" || target.User != nil || target.Fragment != "" || target.Port() != "" {
		return fmt.Errorf("Gemini Web reverse URL is invalid")
	}
	if !isAllowedReverseHost(target.Hostname()) {
		return fmt.Errorf("Gemini Web reverse URL host is not allowed")
	}
	return nil
}

func isAllowedReverseHost(host string) bool {
	switch strings.ToLower(strings.TrimSuffix(host, ".")) {
	case geminiWebHost, googleAccountsHost, contentPushHost:
		return true
	default:
		return false
	}
}

func geminiWebAppURL(authUser string) *url.URL {
	path := protocol.BootstrapAppPathV1
	if authUser != "" {
		path = "/u/" + authUser + protocol.BootstrapAppPathV1
	}
	return &url.URL{Scheme: "https", Host: geminiWebHost, Path: path}
}

func rejectReservedHeaders(headers http.Header) error {
	for name := range headers {
		switch strings.ToLower(strings.TrimSpace(name)) {
		case "cookie", "authorization", "x-goog-authuser", "x-goog-auth-user", "origin", "referer", "user-agent", "host":
			return fmt.Errorf("Gemini Web reverse request overrides a reserved header")
		}
	}
	return nil
}

func copyAllowedHeaders(destination, source http.Header) {
	for name, values := range source {
		for _, value := range values {
			destination.Add(name, value)
		}
	}
}

func validateTransportAuthUser(value string) error {
	for _, character := range strings.TrimSpace(value) {
		if character < '0' || character > '9' {
			return fmt.Errorf("Gemini Web auth_user must be decimal")
		}
	}
	return nil
}

func normalizeTransportProxy(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", nil
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Fragment != "" {
		return "", fmt.Errorf("Gemini Web reverse proxy is invalid")
	}
	return parsed.String(), nil
}

func classifyReverseStatus(statusCode int) *ReverseTransportError {
	switch statusCode {
	case http.StatusUnauthorized:
		return &ReverseTransportError{Code: domain.ErrorAuthenticationFailed, StatusCode: statusCode}
	case http.StatusForbidden:
		return &ReverseTransportError{Code: domain.ErrorUpstreamForbidden, Retryable: true, StatusCode: statusCode}
	case http.StatusTooManyRequests:
		return &ReverseTransportError{Code: domain.ErrorUpstreamRateLimited, Retryable: true, StatusCode: statusCode}
	case http.StatusRequestTimeout, http.StatusGatewayTimeout:
		return &ReverseTransportError{Code: domain.ErrorUpstreamTimeout, Retryable: true, StatusCode: statusCode}
	default:
		return &ReverseTransportError{Code: domain.ErrorInternal, Retryable: statusCode >= http.StatusInternalServerError, StatusCode: statusCode}
	}
}
