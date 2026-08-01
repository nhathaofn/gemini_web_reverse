package geminiweb

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"gemini-web-runtime/internal/domain"
)

const maxGenerateResponseBytes = 8 << 20

// GeminiWebReverseProvider is the only concrete inference provider in the
// runtime. It is account-bound: one Client and one SessionManager are used for
// every request, with no provider selection, fallback, browser, or official
// API path.
type GeminiWebReverseProvider struct {
	client            *Client
	session           *SessionManager
	accountID         string
	streamIdleTimeout time.Duration
	uploadLimits      normalizedUploadLimits
}

// GeminiWebReverseProviderConfig contains account-local behavior for the one
// concrete reverse provider. It is not a provider selection configuration.
type GeminiWebReverseProviderConfig struct {
	StreamIdleTimeout time.Duration
	UploadLimits      UploadLimits
}

func NewGeminiWebReverseProvider(client *Client, session *SessionManager, configs ...GeminiWebReverseProviderConfig) (*GeminiWebReverseProvider, error) {
	if client == nil || session == nil {
		return nil, fmt.Errorf("Gemini Web reverse provider requires client and session")
	}
	if client.AccountID() != session.accountID {
		return nil, fmt.Errorf("Gemini Web reverse provider account mismatch")
	}
	if len(configs) > 1 {
		return nil, fmt.Errorf("Gemini Web reverse provider accepts one configuration")
	}
	streamIdleTimeout := defaultStreamIdleTimeout
	uploadConfig := UploadLimits{}
	if len(configs) == 1 && configs[0].StreamIdleTimeout != 0 {
		streamIdleTimeout = configs[0].StreamIdleTimeout
	}
	if len(configs) == 1 {
		uploadConfig = configs[0].UploadLimits
	}
	if streamIdleTimeout < 0 {
		return nil, fmt.Errorf("Gemini Web reverse stream idle timeout must not be negative")
	}
	uploadLimits, err := normalizeUploadLimits(uploadConfig)
	if err != nil {
		return nil, err
	}
	return &GeminiWebReverseProvider{
		client:            client,
		session:           session,
		accountID:         client.AccountID(),
		streamIdleTimeout: streamIdleTimeout,
		uploadLimits:      uploadLimits,
	}, nil
}

func (p *GeminiWebReverseProvider) AccountID() string {
	if p == nil {
		return ""
	}
	return p.accountID
}

// ProviderGenerateResult carries only private-decoder facts needed to map to
// the fixed canonical response. It never exposes credential or session data.
type ProviderGenerateResult struct {
	Decoded         DecodedGenerateResponse
	Media           []domain.Media
	ProfileVersion  string
	UpstreamRequest string
}

// Generate makes exactly one direct Gemini Web generate request for the
// supplied, already resolved model. Canonical inline data is first uploaded
// through the fixed content-push reverse endpoint when present. Retry/refresh
// policy is invoked by later lifecycle/stream phases; this method never
// changes model, account, or inference mechanism after an error.
func (p *GeminiWebReverseProvider) Generate(ctx context.Context, request domain.GenerateRequest, resolvedModel domain.ResolvedModel, plans ...*ToolRequestPlan) (ProviderGenerateResult, error) {
	ctx = providerContext(ctx)
	toolPlan, err := singleToolRequestPlan(plans)
	if err != nil {
		return ProviderGenerateResult{}, err
	}
	materializedRequest, err := p.materializeInlineData(ctx, request)
	if err != nil {
		return ProviderGenerateResult{}, err
	}
	built, credential, err := p.prepareGenerate(ctx, materializedRequest, resolvedModel, toolPlan)
	if err != nil {
		return ProviderGenerateResult{}, err
	}
	response, err := p.client.transport.Do(ctx, built.Request, credential)
	if err != nil {
		return ProviderGenerateResult{}, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxGenerateResponseBytes+1))
	if err != nil {
		return ProviderGenerateResult{}, &ReverseTransportError{Code: domain.ErrorInternal, Retryable: true}
	}
	if len(body) > maxGenerateResponseBytes {
		return ProviderGenerateResult{}, &ResponseDecodeError{Code: domain.ErrorUpstreamProtocolChanged, Reason: "response exceeds configured safety limit"}
	}
	decoded, err := DecodeGenerateResponse(body)
	if err != nil {
		return ProviderGenerateResult{}, err
	}
	media, err := p.fetchGeneratedMedia(ctx, decoded.Media, credential)
	if err != nil {
		return ProviderGenerateResult{}, err
	}
	return ProviderGenerateResult{
		Decoded:         decoded,
		Media:           media,
		ProfileVersion:  built.ProfileVersion,
		UpstreamRequest: built.UpstreamRequestID,
	}, nil
}

func (p *GeminiWebReverseProvider) prepareGenerate(ctx context.Context, request domain.GenerateRequest, resolvedModel domain.ResolvedModel, toolPlan *ToolRequestPlan) (BuiltGenerateRequest, *CredentialSnapshot, error) {
	if p == nil || p.client == nil || p.session == nil || p.accountID == "" {
		return BuiltGenerateRequest{}, nil, &ReverseTransportError{Code: domain.ErrorAccountUnavailable}
	}
	if resolvedModel.AccountID != p.accountID || strings.TrimSpace(resolvedModel.ID) == "" {
		return BuiltGenerateRequest{}, nil, &RequestBuildError{Code: domain.ErrorModelNotAvailable, Field: "resolved_model", Reason: "does not belong to this reverse account"}
	}
	if err := ctx.Err(); err != nil {
		return BuiltGenerateRequest{}, nil, err
	}
	session, credential, err := p.currentReverseBinding(ctx)
	if err != nil {
		return BuiltGenerateRequest{}, nil, err
	}
	authUser, err := p.client.transport.effectiveAuthUser("", credential.credentialValue())
	if err != nil {
		return BuiltGenerateRequest{}, nil, err
	}
	built, err := BuildGenerateReverseRequest(GenerateBuildInput{
		Request:       request,
		AccountID:     p.accountID,
		ResolvedModel: resolvedModel,
		Session:       session,
		AuthUser:      authUser,
		ToolPlan:      toolPlan,
	})
	if err != nil {
		return BuiltGenerateRequest{}, nil, err
	}
	return built, credential, nil
}

func singleToolRequestPlan(plans []*ToolRequestPlan) (*ToolRequestPlan, error) {
	if len(plans) == 0 {
		return nil, nil
	}
	if len(plans) != 1 {
		return nil, toolDeclarationError(toolFailureInvalidDeclaration)
	}
	return plans[0], nil
}

// currentReverseBinding returns one compatible account session/credential
// snapshot pair. It is shared by generate construction and content-push
// materialization so no caller can supply private session material.
func (p *GeminiWebReverseProvider) currentReverseBinding(ctx context.Context) (*SessionSnapshot, *CredentialSnapshot, error) {
	if p == nil || p.client == nil || p.session == nil || p.accountID == "" {
		return nil, nil, &ReverseTransportError{Code: domain.ErrorAccountUnavailable}
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	session, found := p.session.Snapshot()
	if !found || !time.Now().Before(session.ExpiresAt()) {
		return nil, nil, &SessionError{Code: domain.ErrorSessionRefreshFailed}
	}
	credential, found := p.client.credentialStore.Snapshot()
	if !found || credential.Version() != session.CookieVersion() {
		return nil, nil, &ReverseTransportError{Code: domain.ErrorCredentialExpired}
	}
	return session, credential, nil
}

func providerContext(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}
	return ctx
}

// Refresh is the concrete account-local session refresh used by the runtime
// model resolver and future admin handler. It cannot change the engine or
// select a different provider.
func (p *GeminiWebReverseProvider) Refresh(ctx context.Context) error {
	if p == nil || p.session == nil {
		return &SessionError{Code: domain.ErrorAccountUnavailable}
	}
	return p.session.Refresh(ctx)
}

// ReloadCredentials reloads the operator-provisioned credential snapshot and
// then refreshes this same account's Gemini Web session. The returned error is
// deliberately canonical/safe: filesystem and credential-parser details must
// never escape through an admin response or an operational log.
func (p *GeminiWebReverseProvider) ReloadCredentials(ctx context.Context) error {
	if p == nil || p.client == nil || p.session == nil {
		return &SessionError{Code: domain.ErrorAccountUnavailable}
	}
	if _, err := p.client.ReloadCredentials(); err != nil {
		return &ReverseTransportError{Code: domain.ErrorCredentialExpired}
	}
	return p.session.Refresh(providerContext(ctx))
}

// SetTemporaryCredential replaces the account snapshot only in memory, then
// refreshes the same reverse session/provider path. A failed bootstrap rolls
// back the previous opaque snapshot and session state.
func (p *GeminiWebReverseProvider) SetTemporaryCredential(ctx context.Context, data []byte) error {
	if p == nil || p.client == nil || p.session == nil {
		return &SessionError{Code: domain.ErrorAccountUnavailable}
	}
	previous, err := p.client.PublishTemporaryCredential(data)
	if err != nil {
		return err
	}
	if err := p.session.Refresh(providerContext(ctx)); err != nil {
		p.client.RestoreCredential(previous)
		if previous == nil {
			p.session.Clear()
		} else {
			_ = p.session.Refresh(providerContext(ctx))
		}
		return err
	}
	return nil
}

// ClearTemporaryCredential restores the configured file-backed snapshot. If
// the account has no usable source file, it clears the in-memory snapshot.
func (p *GeminiWebReverseProvider) ClearTemporaryCredential(ctx context.Context) error {
	if p == nil || p.client == nil || p.session == nil {
		return &SessionError{Code: domain.ErrorAccountUnavailable}
	}
	if _, err := p.client.ReloadCredentials(); err != nil {
		p.client.ClearCredential()
		p.session.Clear()
		// A dedicated temporary account may intentionally have only a
		// placeholder source path. Clearing the in-memory overlay is still a
		// successful operation when no file-backed snapshot can be restored.
		return nil
	}
	return p.session.Refresh(providerContext(ctx))
}
