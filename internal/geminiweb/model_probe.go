package geminiweb

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"gemini-web-runtime/internal/domain"
	"gemini-web-runtime/internal/geminiweb/protocol"
	"gemini-web-runtime/internal/models"
)

const (
	maxModelProbeResponseBytes = 1 << 20
	modelProbePrompt           = "Reply with OK."
)

// ModelCapabilityProber performs one lightweight, direct Gemini Web reverse
// request for a discovered account/model. It never calls an official API or a
// second provider. Optional media capabilities are only retained when already
// evidenced by bootstrap/profile data; this text-level probe does not invent
// image/tool/reasoning support it cannot directly observe.
type ModelCapabilityProber struct {
	client  *Client
	session *SessionManager
	now     func() time.Time
}

func NewModelCapabilityProber(client *Client, session *SessionManager) (*ModelCapabilityProber, error) {
	if client == nil || session == nil {
		return nil, fmt.Errorf("Gemini Web model capability prober requires client and session")
	}
	if client.AccountID() != session.accountID {
		return nil, fmt.Errorf("Gemini Web model capability prober account mismatch")
	}
	return &ModelCapabilityProber{client: client, session: session, now: time.Now}, nil
}

// ProbeCapabilities satisfies models.CapabilityProber. The requirements are
// intentionally not promoted to successful capabilities: a successful text
// probe proves model availability/text only, while media and richer behavior
// require their own actual reverse evidence in later phases.
func (p *ModelCapabilityProber) ProbeCapabilities(ctx context.Context, accountID, modelID string, _ models.Requirements) (models.ProbeResult, error) {
	if p == nil || p.client == nil || p.session == nil || strings.TrimSpace(accountID) != p.client.AccountID() || strings.TrimSpace(modelID) == "" {
		return models.ProbeResult{}, &models.ResolutionError{Code: domain.ErrorModelNotAvailable}
	}
	session, found := p.session.Snapshot()
	if !found || !p.now().Before(session.ExpiresAt()) {
		return models.ProbeResult{}, &ReverseTransportError{Code: domain.ErrorSessionBootstrapFailed}
	}
	credential, found := p.client.credentialStore.Snapshot()
	if !found || credential.Version() != session.CookieVersion() {
		return models.ProbeResult{}, &ReverseTransportError{Code: domain.ErrorCredentialExpired}
	}
	authUser, err := p.client.transport.effectiveAuthUser("", credential.credentialValue())
	if err != nil {
		return models.ProbeResult{}, err
	}
	request, err := buildModelProbeRequest(session, modelID, authUser)
	if err != nil {
		return models.ProbeResult{}, err
	}
	response, err := p.client.transport.Do(ctx, request, credential)
	if err != nil {
		return models.ProbeResult{}, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxModelProbeResponseBytes+1))
	if err != nil {
		return models.ProbeResult{}, fmt.Errorf("read Gemini Web model capability probe: %w", err)
	}
	if len(body) > maxModelProbeResponseBytes {
		return models.ProbeResult{}, &ReverseTransportError{Code: domain.ErrorUpstreamProtocolChanged}
	}
	if strings.Contains(string(body), "BardErrorInfo") {
		return models.ProbeResult{VerifiedAt: p.now().UTC()}, nil
	}
	if !strings.Contains(string(body), `"`+protocol.V1RecordNameWRBFR+`"`) {
		return models.ProbeResult{}, &ReverseTransportError{Code: domain.ErrorUpstreamProtocolChanged}
	}
	return models.ProbeResult{
		Capabilities: domain.CapabilitySet{Text: true},
		Entitled:     true,
		Healthy:      true,
		VerifiedAt:   p.now().UTC(),
	}, nil
}

func buildModelProbeRequest(session *SessionSnapshot, modelID, authUser string) (ReverseRequest, error) {
	if session == nil || strings.TrimSpace(modelID) == "" {
		return ReverseRequest{}, &ReverseTransportError{Code: domain.ErrorModelNotAvailable}
	}
	profile := protocol.Current()
	if err := profile.Validate(); err != nil {
		return ReverseRequest{}, &ReverseTransportError{Code: domain.ErrorUpstreamProtocolChanged}
	}
	requestID, err := newModelProbeRequestID()
	if err != nil {
		return ReverseRequest{}, err
	}
	payload := profile.NewGeneratePayloadTemplate()
	message, err := profile.NewTextMessageContent(modelProbePrompt)
	if err != nil {
		return ReverseRequest{}, err
	}
	payload[protocol.V1GenerateFieldMessage] = message
	if language := session.languageValue(); language != "" {
		payload[protocol.V1GenerateFieldLanguage] = []any{language}
	}
	payload[protocol.V1GenerateFieldModel] = strings.TrimSpace(modelID)
	payload[protocol.V1GenerateFieldRequestID] = requestID
	innerJSON, err := json.Marshal(payload)
	if err != nil {
		return ReverseRequest{}, fmt.Errorf("encode Gemini Web model capability payload: %w", err)
	}
	outerJSON, err := profile.EncodeGenerateEnvelope(string(innerJSON))
	if err != nil {
		return ReverseRequest{}, fmt.Errorf("encode Gemini Web model capability envelope: %w", err)
	}
	rpc := profile.GenerateRPC()
	form := url.Values{}
	form.Set(rpc.FormRequestField, string(outerJSON))
	form.Set(rpc.FormXSRFField, session.xsrfTokenValue())
	query := url.Values{}
	query.Set(rpc.QueryBuildLabel, session.buildLabelValue())
	query.Set(rpc.QueryRequestID, requestID)
	query.Set(rpc.QueryResponseType, rpc.ChunkResponseType)
	query.Set(rpc.QueryXSRF, session.xsrfTokenValue())
	if language := session.languageValue(); language != "" {
		query.Set(rpc.QueryLanguage, language)
	}
	if sessionID := session.sessionIDValue(); sessionID != "" {
		query.Set(rpc.QuerySessionID, sessionID)
	}
	return ReverseRequest{
		Method:      http.MethodPost,
		URL:         geminiWebRPCURL(authUser, rpc.Path, query),
		Body:        strings.NewReader(form.Encode()),
		ContentType: "application/x-www-form-urlencoded;charset=utf-8",
		Timeout:     30 * time.Second,
	}, nil
}

func geminiWebRPCURL(authUser, path string, query url.Values) *url.URL {
	if authUser != "" {
		path = "/u/" + authUser + path
	}
	return &url.URL{Scheme: "https", Host: geminiWebHost, Path: path, RawQuery: query.Encode()}
}

func newModelProbeRequestID() (string, error) {
	bytes := make([]byte, 12)
	if _, err := rand.Read(bytes); err != nil {
		return "", fmt.Errorf("generate Gemini Web probe request ID: %w", err)
	}
	return "probe_" + hex.EncodeToString(bytes), nil
}
