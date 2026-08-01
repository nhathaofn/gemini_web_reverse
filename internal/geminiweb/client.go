package geminiweb

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"gemini-web-runtime/internal/domain"
	"gemini-web-runtime/internal/geminiweb/protocol"
)

// ClientConfig is account-bound reverse transport configuration. It contains
// no generic base URL and therefore cannot be used to turn this runtime into a
// multi-provider or arbitrary HTTP client.
type ClientConfig struct {
	AccountID        string
	AuthUser         string
	Proxy            string
	RequestTimeout   time.Duration
	BootstrapTimeout time.Duration
	Now              func() time.Time
	RoundTripper     http.RoundTripper
}

// Client joins one operator-managed credential store to one fixed Gemini Web
// reverse transport. Session/bootstrap functionality is added in later Phase 3
// tasks without changing that one-to-one association.
type Client struct {
	accountID        string
	credentialStore  *CredentialStore
	transport        *ReverseTransport
	bootstrapTimeout time.Duration
}

func NewClient(config ClientConfig, credentialStore *CredentialStore) (*Client, error) {
	if strings.TrimSpace(config.AccountID) == "" {
		return nil, fmt.Errorf("Gemini Web client account ID is required")
	}
	if credentialStore == nil {
		return nil, fmt.Errorf("Gemini Web client credential store is required")
	}
	transport, err := NewReverseTransport(ReverseTransportConfig{
		AccountID:      config.AccountID,
		AuthUser:       config.AuthUser,
		Proxy:          config.Proxy,
		RequestTimeout: config.RequestTimeout,
		Now:            config.Now,
		RoundTripper:   config.RoundTripper,
	})
	if err != nil {
		return nil, err
	}
	bootstrapTimeout := config.BootstrapTimeout
	if bootstrapTimeout == 0 {
		bootstrapTimeout = 30 * time.Second
	}
	if bootstrapTimeout < 0 {
		return nil, fmt.Errorf("Gemini Web bootstrap timeout must not be negative")
	}
	return &Client{
		accountID:        strings.TrimSpace(config.AccountID),
		credentialStore:  credentialStore,
		transport:        transport,
		bootstrapTimeout: bootstrapTimeout,
	}, nil
}

func (c *Client) AccountID() string { return c.accountID }

// Do uses the currently published immutable credential snapshot. The caller
// cannot inject a cookie or authorization header because ReverseTransport
// overwrites those values from the snapshot.
func (c *Client) Do(ctx context.Context, request ReverseRequest) (*http.Response, error) {
	snapshot, found := c.credentialStore.Snapshot()
	if !found {
		return nil, &ReverseTransportError{Code: domain.ErrorCredentialExpired}
	}
	return c.transport.Do(ctx, request, snapshot)
}

// ReloadCredentials is the account-local implementation used by lifecycle and
// future admin wiring. Its result remains opaque outside geminiweb.
func (c *Client) ReloadCredentials() (*CredentialSnapshot, error) {
	return c.credentialStore.Load()
}

// ReloadCredentialsIfChanged provides mtime-triggered reload to lifecycle
// code. A failed parse never replaces the previously published snapshot.
func (c *Client) ReloadCredentialsIfChanged() (*CredentialSnapshot, bool, error) {
	return c.credentialStore.ReloadIfChanged()
}

// PublishTemporaryCredential installs an opaque in-memory credential overlay.
// The raw bytes are parsed only by geminiweb and never written to disk.
func (c *Client) PublishTemporaryCredential(data []byte) (*CredentialSnapshot, error) {
	if c == nil || c.credentialStore == nil {
		return nil, &CredentialError{Code: CredentialMissingMaterial}
	}
	return c.credentialStore.PublishTemporary(data)
}

func (c *Client) RestoreCredential(snapshot *CredentialSnapshot) {
	if c == nil || c.credentialStore == nil {
		return
	}
	c.credentialStore.Restore(snapshot)
}

func (c *Client) ClearCredential() {
	if c == nil || c.credentialStore == nil {
		return
	}
	c.credentialStore.Clear()
}

// RotateCredentials invokes the fixed Gemini Web supporting rotation endpoint
// when the current credential includes a rotatable 1PSID. A received update is
// held only in the in-memory snapshot; it is never written to disk or logs.
func (c *Client) RotateCredentials(ctx context.Context) (bool, error) {
	snapshot, found := c.credentialStore.Snapshot()
	if !found {
		return false, &ReverseTransportError{Code: domain.ErrorCredentialExpired}
	}
	if snapshot.credentialValue().secure1PSIDValue() == "" {
		return false, nil
	}
	response, err := c.transport.Do(ctx, ReverseRequest{
		Method:      http.MethodPost,
		URL:         &url.URL{Scheme: "https", Host: googleAccountsHost, Path: protocol.CookieRotatePathV1},
		Body:        bytes.NewBufferString(`[000,"-0000000000000000000"]`),
		ContentType: "application/json",
		Timeout:     5 * time.Second,
	}, snapshot)
	if err != nil {
		return false, err
	}
	defer response.Body.Close()
	for _, cookie := range response.Cookies() {
		if cookie.Name != cookieSecure1PSIDTS || cookie.Value == "" {
			continue
		}
		_, changed, err := c.credentialStore.PublishRotatedPSIDTS(snapshot, cookie.Value)
		return changed, err
	}
	return false, nil
}
