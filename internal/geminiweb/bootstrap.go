package geminiweb

import (
	"context"
	"fmt"
	"io"
	"net/http"

	"gemini-web-runtime/internal/domain"
	"gemini-web-runtime/internal/geminiweb/protocol"
)

const maxBootstrapBytes = 8 << 20

// Bootstrap performs the fixed Gemini Web bootstrap request and decodes the
// dynamically discovered private session metadata. No static build label or
// fallback model is supplied when a field is missing.
func (c *Client) Bootstrap(ctx context.Context) (protocol.BootstrapData, error) {
	attempt, err := c.bootstrap(ctx)
	if err != nil {
		return protocol.BootstrapData{}, err
	}
	return attempt.data, nil
}

type bootstrapAttempt struct {
	data       protocol.BootstrapData
	credential *CredentialSnapshot
}

func (c *Client) bootstrap(ctx context.Context) (bootstrapAttempt, error) {
	snapshot, _, err := c.ReloadCredentialsIfChanged()
	if err != nil {
		return bootstrapAttempt{}, err
	}
	if snapshot == nil {
		return bootstrapAttempt{}, &ReverseTransportError{Code: domain.ErrorCredentialExpired}
	}
	authUser, err := c.transport.effectiveAuthUser("", snapshot.credentialValue())
	if err != nil {
		return bootstrapAttempt{}, err
	}
	response, err := c.transport.Do(ctx, ReverseRequest{
		Method:  http.MethodGet,
		URL:     geminiWebAppURL(authUser),
		Timeout: c.bootstrapTimeout,
	}, snapshot)
	if err != nil {
		return bootstrapAttempt{}, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxBootstrapBytes+1))
	if err != nil {
		return bootstrapAttempt{}, fmt.Errorf("read Gemini Web bootstrap response: %w", err)
	}
	if len(body) > maxBootstrapBytes {
		return bootstrapAttempt{}, fmt.Errorf("Gemini Web bootstrap response exceeds configured safety limit")
	}
	data, err := protocol.ParseBootstrap(body)
	if err != nil {
		return bootstrapAttempt{}, err
	}
	return bootstrapAttempt{data: data, credential: snapshot}, nil
}
