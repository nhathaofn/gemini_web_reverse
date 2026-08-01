// Package runtime owns the single canonical reverse-inference orchestration.
// It deliberately depends on the concrete Gemini Web reverse provider rather
// than defining a provider interface or fallback registry.
package runtime

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"gemini-web-runtime/internal/accounts"
	"gemini-web-runtime/internal/domain"
	"gemini-web-runtime/internal/geminiweb"
	"gemini-web-runtime/internal/models"
	"gemini-web-runtime/internal/observability"
)

type ServiceConfig struct {
	AccountPool                        *accounts.Pool
	ModelResolver                      *models.Resolver
	ReverseProviders                   map[string]*geminiweb.GeminiWebReverseProvider
	ToolEmulation                      geminiweb.ToolEmulationConfig
	AllowCrossAccountRetryBeforeStream bool
	Logger                             *observability.Logger
	Metrics                            *observability.Metrics
	TemporaryCredentialAccount         string
	TemporaryCredentialTTL             time.Duration
}

type Service struct {
	accounts         *accounts.Pool
	resolver         *models.Resolver
	providers        map[string]*geminiweb.GeminiWebReverseProvider
	toolConfig       geminiweb.ToolEmulationConfig
	allowCrossAcct   bool
	logger           *observability.Logger
	metrics          *observability.Metrics
	temporaryAccount string
	temporaryTTL     time.Duration
	temporaryMu      sync.Mutex
	temporaryTimers  map[string]*time.Timer

	cancelMu sync.Mutex
	cancels  map[string]context.CancelFunc
}

func NewService(config ServiceConfig) (*Service, error) {
	if config.AccountPool == nil {
		return nil, fmt.Errorf("runtime account pool is required")
	}
	if config.ModelResolver == nil {
		return nil, fmt.Errorf("runtime model resolver is required")
	}
	temporaryAccount := strings.TrimSpace(config.TemporaryCredentialAccount)
	temporaryTTL := config.TemporaryCredentialTTL
	if temporaryAccount != "" {
		if _, found := config.AccountPool.Get(temporaryAccount); !found {
			return nil, fmt.Errorf("temporary credential account is not registered")
		}
		if temporaryTTL <= 0 {
			return nil, fmt.Errorf("temporary credential TTL must be positive")
		}
	}
	providers := make(map[string]*geminiweb.GeminiWebReverseProvider, len(config.ReverseProviders))
	for accountID, provider := range config.ReverseProviders {
		if provider == nil || provider.AccountID() != accountID {
			return nil, fmt.Errorf("runtime reverse provider binding is invalid")
		}
		if _, found := config.AccountPool.Get(accountID); !found {
			return nil, fmt.Errorf("runtime reverse provider account is not registered")
		}
		providers[accountID] = provider
	}
	return &Service{
		accounts:         config.AccountPool,
		resolver:         config.ModelResolver,
		providers:        providers,
		toolConfig:       config.ToolEmulation,
		allowCrossAcct:   config.AllowCrossAccountRetryBeforeStream,
		logger:           config.Logger,
		metrics:          config.Metrics,
		cancels:          make(map[string]context.CancelFunc),
		temporaryAccount: temporaryAccount,
		temporaryTTL:     temporaryTTL,
		temporaryTimers:  make(map[string]*time.Timer),
	}, nil
}

func (s *Service) ListModels() []domain.ResolvedModel { return s.resolver.ListResolvedModels() }

func (s *Service) AccountSummaries() []domain.AccountSummary {
	if s == nil || s.accounts == nil {
		return nil
	}
	return s.accounts.Summaries(time.Now())
}

func (s *Service) Ready() bool {
	if s == nil || s.accounts == nil || len(s.providers) == 0 {
		return false
	}
	for _, summary := range s.AccountSummaries() {
		if summary.Status == domain.AccountReady {
			return true
		}
	}
	return false
}

func (s *Service) RefreshAccount(ctx context.Context, accountID string) error {
	provider, found := s.providers[accountID]
	if !found {
		return s.safeRuntimeError(&accounts.SelectionError{Code: domain.ErrorAccountUnavailable}, "", accountID)
	}
	if err := provider.Refresh(ctx); err != nil {
		return s.safeRuntimeError(err, "", accountID)
	}
	return nil
}

func (s *Service) ReloadAccountCredentials(ctx context.Context, accountID string) error {
	provider, found := s.providers[accountID]
	if !found {
		return s.safeRuntimeError(&accounts.SelectionError{Code: domain.ErrorAccountUnavailable}, "", accountID)
	}
	if err := provider.ReloadCredentials(ctx); err != nil {
		return s.safeRuntimeError(err, "", accountID)
	}
	return nil
}

// SetTemporaryCredential accepts opaque bytes only for the explicitly
// configured temporary account. geminiweb parses the credential and owns all
// secret material; the canonical GenerateRequest remains unchanged.
func (s *Service) SetTemporaryCredential(ctx context.Context, accountID string, data []byte) error {
	if s == nil || s.temporaryAccount == "" || strings.TrimSpace(accountID) != s.temporaryAccount {
		return s.safeRuntimeError(&accounts.SelectionError{Code: domain.ErrorAccountUnavailable}, "", accountID)
	}
	provider, found := s.providers[accountID]
	if !found {
		return s.safeRuntimeError(&accounts.SelectionError{Code: domain.ErrorAccountUnavailable}, "", accountID)
	}
	if err := provider.SetTemporaryCredential(ctx, data); err != nil {
		return s.safeRuntimeError(err, "", accountID)
	}
	s.temporaryMu.Lock()
	if timer := s.temporaryTimers[accountID]; timer != nil {
		timer.Stop()
	}
	s.temporaryTimers[accountID] = time.AfterFunc(s.temporaryTTL, func() {
		_ = s.ClearTemporaryCredential(context.Background(), accountID)
	})
	s.temporaryMu.Unlock()
	return nil
}

func (s *Service) ClearTemporaryCredential(ctx context.Context, accountID string) error {
	if s == nil || s.temporaryAccount == "" || strings.TrimSpace(accountID) != s.temporaryAccount {
		return s.safeRuntimeError(&accounts.SelectionError{Code: domain.ErrorAccountUnavailable}, "", accountID)
	}
	provider, found := s.providers[accountID]
	if !found {
		return s.safeRuntimeError(&accounts.SelectionError{Code: domain.ErrorAccountUnavailable}, "", accountID)
	}
	s.temporaryMu.Lock()
	if timer := s.temporaryTimers[accountID]; timer != nil {
		timer.Stop()
		delete(s.temporaryTimers, accountID)
	}
	s.temporaryMu.Unlock()
	if err := provider.ClearTemporaryCredential(ctx); err != nil {
		return s.safeRuntimeError(err, "", accountID)
	}
	return nil
}

func (s *Service) Close() {
	if s == nil {
		return
	}
	s.temporaryMu.Lock()
	for accountID, timer := range s.temporaryTimers {
		timer.Stop()
		delete(s.temporaryTimers, accountID)
	}
	s.temporaryMu.Unlock()
}

func (s *Service) selectAccount(request domain.GenerateRequest) (*accounts.Account, error) {
	filter := accounts.CandidateFilter(nil)
	if request.AccountPolicy.Mode == domain.AccountPolicyAuto {
		filter = func(account *accounts.Account) bool { return s.resolver.CanSatisfy(account.ID(), request) }
	}
	return s.accounts.Select(accounts.SelectionCriteria{
		AccountPolicy: request.AccountPolicy,
		Conversation:  request.Conversation,
		Filter:        filter,
		Score:         func(account *accounts.Account) int { return s.resolver.ScoreForAccount(account.ID(), request) },
	})
}

func (s *Service) selectAndResolve(ctx context.Context, request domain.GenerateRequest) (*accounts.Account, models.Resolution, func(), error) {
	account, err := s.selectAccount(request)
	if err != nil {
		return nil, models.Resolution{}, nil, err
	}
	release, err := account.Acquire(ctx)
	if err != nil {
		return nil, models.Resolution{}, nil, &accounts.SelectionError{Code: domain.ErrorAccountOverloaded}
	}
	resolution, err := s.resolver.Resolve(ctx, account.ID(), request)
	if err != nil {
		if s.metrics != nil {
			s.metrics.ObserveModelResolution(false)
		}
		release()
		return nil, models.Resolution{}, nil, err
	}
	if s.metrics != nil {
		s.metrics.ObserveModelResolution(true)
	}
	return account, resolution, release, nil
}

func (s *Service) markOutcome(account *accounts.Account, err error) {
	if account == nil {
		return
	}
	code := errorCode(err)
	switch code {
	case domain.ErrorUpstreamRateLimited, domain.ErrorUpstreamForbidden:
		account.MarkCooldown(code, time.Now())
	case domain.ErrorAuthenticationFailed, domain.ErrorCredentialExpired, domain.ErrorSessionBootstrapFailed, domain.ErrorSessionRefreshFailed:
		account.MarkUnhealthy(code, time.Now())
	case domain.ErrorUpstreamProtocolChanged, domain.ErrorStreamDecodeFailed, domain.ErrorUpstreamTimeout:
		account.MarkDegraded(code, time.Now())
	case "":
		account.MarkReady(time.Now())
	default:
		account.MarkDegraded(code, time.Now())
	}
}

func (s *Service) safeRuntimeError(err error, requestID, accountID string) *domain.RuntimeError {
	if err == nil {
		return nil
	}
	if runtimeErr, ok := err.(*domain.RuntimeError); ok {
		copy := *runtimeErr
		if copy.RequestID == "" {
			copy.RequestID = requestID
		}
		if copy.AccountID == "" {
			copy.AccountID = accountID
		}
		copy.Engine = domain.EngineGeminiWebReverse
		if copy.Message == "" {
			copy.Message = safeErrorMessage(copy.Code)
		}
		copy.Retryable = copy.Retryable || retryableCode(copy.Code)
		return &copy
	}
	code := errorCode(err)
	if code == "" {
		if errors.Is(err, context.DeadlineExceeded) {
			code = domain.ErrorUpstreamTimeout
		} else {
			code = domain.ErrorInternal
		}
	}
	result := domain.NewRuntimeError(code, safeErrorMessage(code), requestID)
	result.AccountID = accountID
	result.Retryable = retryableCode(code)
	return &result
}

func errorCode(err error) domain.ErrorCode {
	var credential *geminiweb.CredentialError
	if errors.As(err, &credential) {
		return domain.ErrorInvalidRequest
	}
	var selection *accounts.SelectionError
	if errors.As(err, &selection) {
		return selection.Code
	}
	var resolution *models.ResolutionError
	if errors.As(err, &resolution) {
		return resolution.Code
	}
	var transport *geminiweb.ReverseTransportError
	if errors.As(err, &transport) {
		return transport.Code
	}
	var build *geminiweb.RequestBuildError
	if errors.As(err, &build) {
		return build.Code
	}
	var decoded *geminiweb.ResponseDecodeError
	if errors.As(err, &decoded) {
		return decoded.Code
	}
	var stream *geminiweb.StreamDecodeError
	if errors.As(err, &stream) {
		return stream.Code
	}
	var session *geminiweb.SessionError
	if errors.As(err, &session) {
		return session.Code
	}
	var upload *geminiweb.UploadError
	if errors.As(err, &upload) {
		return upload.Code
	}
	var tool *geminiweb.ToolEmulationError
	if errors.As(err, &tool) {
		return tool.Code
	}
	var validation *domain.RequestValidationError
	if errors.As(err, &validation) {
		return domain.ErrorInvalidRequest
	}
	return ""
}

func safeErrorMessage(code domain.ErrorCode) string {
	if code == domain.ErrorInvalidRequest {
		return "canonical runtime request is invalid"
	}
	return "canonical reverse runtime request failed"
}

func retryableCode(code domain.ErrorCode) bool {
	switch code {
	case domain.ErrorUpstreamRateLimited, domain.ErrorUpstreamTimeout, domain.ErrorSessionRefreshFailed, domain.ErrorAccountOverloaded:
		return true
	default:
		return false
	}
}

func (s *Service) requestLog(request domain.GenerateRequest, accountID, resolvedModel, profile string, started time.Time, attempts int, err error) {
	if s.logger == nil {
		return
	}
	outcome := observability.RequestOutcomeSuccess
	code := domain.ErrorCode("")
	if err != nil {
		outcome = observability.RequestOutcomeFailure
		code = errorCode(err)
	}
	s.logger.Request(observability.RequestLog{RequestID: request.RequestID, AccountID: accountID, RequestedModel: request.ModelSelector.Value, ResolvedModel: resolvedModel, ProtocolProfile: profile, Stream: request.Options.Stream, Outcome: outcome, Latency: time.Since(started), UpstreamAttempts: attempts, ErrorCode: code})
}
