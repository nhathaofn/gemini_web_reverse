// Package app owns the process-level runtime skeleton.
package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sort"
	"time"

	"gemini-web-runtime/internal/accounts"
	internalapi "gemini-web-runtime/internal/api"
	"gemini-web-runtime/internal/config"
	"gemini-web-runtime/internal/domain"
	"gemini-web-runtime/internal/geminiweb"
	"gemini-web-runtime/internal/models"
	"gemini-web-runtime/internal/observability"
	"gemini-web-runtime/internal/runtime"
	"gemini-web-runtime/internal/security"
)

// Module is the composition root while the runtime is assembled phase by
// phase. It owns no alternate provider: its account/credential dependencies
// exist solely for the eventual GeminiWebReverseProvider.
type Module struct {
	config           config.Config
	logger           *observability.Logger
	metrics          *observability.Metrics
	accountPool      *accounts.Pool
	credentialStores map[string]*geminiweb.CredentialStore
	clients          map[string]*geminiweb.Client
	sessions         map[string]*geminiweb.SessionManager
	modelProbers     map[string]*geminiweb.ModelCapabilityProber
	reverseProviders map[string]*geminiweb.GeminiWebReverseProvider
	modelRegistry    *models.Registry
	capabilityProbe  *models.CapabilityProbeCoordinator
	modelResolver    *models.Resolver
	runtimeService   *runtime.Service
}

// New validates the fixed reverse-only engine before the process can start.
func New(cfg config.Config, logger *log.Logger) (*Module, error) {
	if err := (ReverseOnlyGuard{}).Validate(cfg); err != nil {
		return nil, err
	}
	observability.ApplyRuntimeSafety(cfg.Runtime.Environment)
	if logger == nil {
		logger = log.Default()
	}
	safeLogger, err := observability.NewLogger(observability.LoggerConfig{
		Sink:        logger,
		Level:       cfg.Observability.LogLevel,
		Environment: cfg.Runtime.Environment,
		InstanceID:  cfg.Runtime.InstanceID,
	})
	if err != nil {
		return nil, err
	}
	if cfg.Reverse.BuildLabelOverride != "" {
		// Record activation without emitting the private override value.
		safeLogger.Lifecycle(observability.LifecycleLog{
			Event:  observability.LifecycleBuildLabelOverrideActive,
			Status: "configured",
		})
	}
	var metrics *observability.Metrics
	if cfg.Observability.MetricsEnabled {
		metrics = observability.NewMetrics()
	}
	pool := accounts.NewPool(time.Now)
	modelRegistry, err := models.NewRegistry(models.RegistryConfig{TTL: cfg.Reverse.ModelRegistryTTL})
	if err != nil {
		return nil, err
	}
	credentialStores := make(map[string]*geminiweb.CredentialStore)
	clients := make(map[string]*geminiweb.Client)
	sessions := make(map[string]*geminiweb.SessionManager)
	modelProbers := make(map[string]*geminiweb.ModelCapabilityProber)
	reverseProviders := make(map[string]*geminiweb.GeminiWebReverseProvider)
	for _, accountConfig := range cfg.Accounts {
		if !accountConfig.Enabled {
			continue
		}
		account, err := pool.Add(accounts.AccountSpec{
			ID:             accountConfig.ID,
			AuthUser:       accountConfig.AuthUser,
			Proxy:          accountConfig.Proxy,
			MaxConcurrency: accountConfig.MaxConcurrency,
		})
		if err != nil {
			return nil, err
		}
		if err := modelRegistry.EnsureAccount(accountConfig.ID); err != nil {
			return nil, err
		}
		store, err := geminiweb.NewCredentialStore(accountConfig.CredentialFile, geminiweb.CredentialStoreOptions{})
		if err != nil {
			return nil, err
		}
		client, err := geminiweb.NewClient(geminiweb.ClientConfig{
			AccountID:        accountConfig.ID,
			AuthUser:         accountConfig.AuthUser,
			Proxy:            accountConfig.Proxy,
			RequestTimeout:   cfg.Reverse.RequestTimeout,
			BootstrapTimeout: cfg.Reverse.BootstrapTimeout,
		}, store)
		if err != nil {
			return nil, err
		}
		session, err := geminiweb.NewSessionManager(client, geminiweb.SessionManagerConfig{
			AccountID:           accountConfig.ID,
			RefreshBeforeExpiry: cfg.Reverse.RefreshBeforeExpiry,
			BuildLabelOverride:  cfg.Reverse.BuildLabelOverride,
			Hooks: geminiweb.SessionHooks{
				OnModels: func(accountID string, records []domain.ModelRecord) {
					if metrics != nil {
						metrics.ObserveModelDiscovery()
					}
					if _, _, publishErr := modelRegistry.PublishFromBootstrap(accountID, records); publishErr != nil {
						safeLogger.Lifecycle(observability.LifecycleLog{
							Event:     observability.LifecycleModelDiscoveryUnavailable,
							AccountID: accountID,
							Status:    "unavailable",
							ErrorCode: domain.ErrorUpstreamProtocolChanged,
						})
					}
				},
				OnReady: func() {
					account.MarkReady(time.Now())
					observeAccountMetrics(metrics, pool)
				},
				OnDegraded: func(code domain.ErrorCode) {
					account.MarkDegraded(code, time.Now())
					observeAccountMetrics(metrics, pool)
				},
				OnUnhealthy: func(code domain.ErrorCode) {
					account.MarkUnhealthy(code, time.Now())
					observeAccountMetrics(metrics, pool)
				},
				OnRefreshResult: func(success bool) {
					if metrics != nil {
						metrics.ObserveSessionRefresh(success)
					}
				},
				OnCredentialRotated: func() {
					if metrics != nil {
						metrics.ObserveCookieRotation()
					}
				},
			},
		})
		if err != nil {
			return nil, err
		}
		modelProber, err := geminiweb.NewModelCapabilityProber(client, session)
		if err != nil {
			return nil, err
		}
		reverseProvider, err := geminiweb.NewGeminiWebReverseProvider(client, session, geminiweb.GeminiWebReverseProviderConfig{
			StreamIdleTimeout: cfg.Reverse.StreamIdleTimeout,
			UploadLimits: geminiweb.UploadLimits{
				MaxFiles:      cfg.Uploads.MaxFiles,
				MaxFileBytes:  cfg.Uploads.MaxFileBytes,
				MaxTotalBytes: cfg.Uploads.MaxTotalBytes,
			},
		})
		if err != nil {
			return nil, err
		}
		credentialStores[accountConfig.ID] = store
		clients[accountConfig.ID] = client
		sessions[accountConfig.ID] = session
		modelProbers[accountConfig.ID] = modelProber
		reverseProviders[accountConfig.ID] = reverseProvider
	}

	module := &Module{
		config:           cfg,
		logger:           safeLogger,
		metrics:          metrics,
		accountPool:      pool,
		credentialStores: credentialStores,
		clients:          clients,
		sessions:         sessions,
		modelProbers:     modelProbers,
		reverseProviders: reverseProviders,
		modelRegistry:    modelRegistry,
	}
	capabilityProbe, err := models.NewCapabilityProbeCoordinator(models.CapabilityProbeConfig{
		Registry: modelRegistry,
		Prober:   models.CapabilityProbeFunc(module.ProbeCapabilities),
	})
	if err != nil {
		return nil, err
	}
	module.capabilityProbe = capabilityProbe
	resolver, err := models.NewResolver(models.ResolverConfig{
		Registry:        modelRegistry,
		Refresher:       models.RefreshModelsFunc(module.RefreshModels),
		CapabilityProbe: capabilityProbe,
		DefaultPolicy:   cfg.Routing.DefaultPolicy,
	})
	if err != nil {
		return nil, err
	}
	module.modelResolver = resolver
	runtimeService, err := runtime.NewService(runtime.ServiceConfig{
		AccountPool:      pool,
		ModelResolver:    resolver,
		ReverseProviders: reverseProviders,
		ToolEmulation: geminiweb.ToolEmulationConfig{
			Enabled:             cfg.Tools.EmulationEnabled,
			RequireRequestOptIn: cfg.Tools.RequireExplicitRequestOptIn,
			StrictEnvelope:      cfg.Tools.StrictEnvelope,
			MaxDeclarations:     cfg.Tools.MaxDeclarations,
			MaxDescriptionBytes: cfg.Tools.MaxDescriptionBytes,
			MaxSchemaBytes:      cfg.Tools.MaxSchemaBytes,
			MaxSchemaDepth:      cfg.Tools.MaxSchemaDepth,
			MaxCalls:            cfg.Tools.MaxCalls,
			MaxEnvelopeBytes:    cfg.Tools.MaxEnvelopeBytes,
			MaxArgumentsBytes:   cfg.Tools.MaxArgumentsBytes,
			MaxArgumentsDepth:   cfg.Tools.MaxArgumentsDepth,
		},
		AllowCrossAccountRetryBeforeStream: cfg.Routing.AllowCrossAccountRetryBeforeStream,
		Logger:                             safeLogger,
		Metrics:                            metrics,
		TemporaryCredentialAccount:         temporaryCredentialAccount(cfg),
		TemporaryCredentialTTL:             temporaryCredentialTTL(cfg),
	})
	if err != nil {
		return nil, err
	}
	module.runtimeService = runtimeService
	return module, nil
}

// Start loads safe, immutable credential snapshots for configured reverse
// accounts. A loaded credential does not make an account ready: Phase 3 must
// still bootstrap a valid Gemini Web session before selection can use it.
func (m *Module) Start(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	for _, accountID := range m.configuredAccountIDs() {
		if _, err := m.loadCredential(accountID); err != nil {
			m.logger.Lifecycle(observability.LifecycleLog{
				Event:     observability.LifecycleCredentialUnavailable,
				AccountID: accountID,
				Status:    "unavailable",
				ErrorCode: domain.ErrorCredentialExpired,
			})
			observeAccountMetrics(m.metrics, m.accountPool)
			continue
		}
		if err := m.sessions[accountID].Start(ctx); err != nil {
			m.logger.Lifecycle(observability.LifecycleLog{
				Event:     observability.LifecycleSessionUnavailable,
				AccountID: accountID,
				Status:    "unavailable",
				ErrorCode: sessionErrorCode(err),
			})
			observeAccountMetrics(m.metrics, m.accountPool)
		}
	}

	m.logger.Lifecycle(observability.LifecycleLog{
		Event:  observability.LifecycleRuntimeInitialized,
		Status: "initialized",
		Count:  len(m.credentialStores),
	})
	observeAccountMetrics(m.metrics, m.accountPool)
	return nil
}

// AccountPool exposes only secret-free account state to later runtime and API
// wiring. It never exposes a provider selector.
func (m *Module) AccountPool() *accounts.Pool { return m.accountPool }

// ModelRegistry exposes only reverse-discovered, secret-free account model
// facts. It is the single model source for later resolver/provider wiring.
func (m *Module) ModelRegistry() *models.Registry { return m.modelRegistry }

// ModelResolver is a fixed, account-scoped reverse-model resolver. It is not
// a provider router and receives only Gemini Web discovery facts.
func (m *Module) ModelResolver() *models.Resolver { return m.modelResolver }

// RuntimeService exposes the single canonical inference service. It has only
// account-bound GeminiWebReverseProvider instances and no provider router.
func (m *Module) RuntimeService() *runtime.Service { return m.runtimeService }

// Metrics returns the fixed redacted in-process metric aggregate when metrics
// are enabled. It exposes no listener or mutable label registry, so callers
// cannot turn it into an unreviewed public diagnostic surface.
func (m *Module) Metrics() *observability.Metrics {
	if m == nil {
		return nil
	}
	return m.metrics
}

// NewInternalServer composes the fixed canonical route set, its service-token
// boundary, and delivery-only HTTP lifecycle configuration. The API handler
// receives only runtime.Service; it never sees the app's credential stores,
// Gemini Web clients, sessions, or raw service-token material.
func (m *Module) NewInternalServer() (*internalapi.Server, error) {
	if m == nil || m.runtimeService == nil {
		return nil, fmt.Errorf("runtime module is unavailable")
	}
	routes, err := internalapi.NewRoutes(m.runtimeService, internalapi.RoutesConfig{
		HeartbeatInterval: m.config.Streaming.HeartbeatInterval,
		MaxBodyBytes:      m.config.Server.MaxBodyBytes,
	})
	if err != nil {
		return nil, err
	}

	authConfig := internalapi.AuthConfig{
		AllowUnauthenticatedLoopback: m.config.Auth.AllowUnauthenticatedLoopback,
		Environment:                  m.config.Runtime.Environment,
		BoundHost:                    m.config.Server.Host,
	}
	if !authConfig.AllowUnauthenticatedLoopback {
		inferenceToken, err := security.LoadServiceTokenFile(m.config.Auth.InferenceTokenFile)
		if err != nil {
			return nil, fmt.Errorf("internal inference authentication is unavailable: %w", err)
		}
		adminToken, err := security.LoadServiceTokenFile(m.config.Auth.AdminTokenFile)
		if err != nil {
			return nil, fmt.Errorf("internal admin authentication is unavailable: %w", err)
		}
		authConfig.InferenceToken = inferenceToken
		authConfig.AdminToken = adminToken
	}
	authorizer, err := internalapi.NewAuthorizer(authConfig)
	if err != nil {
		return nil, err
	}
	return internalapi.NewServer(authorizer.Wrap(routes), internalapi.ServerConfig{
		Host:         m.config.Server.Host,
		Port:         m.config.Server.Port,
		ReadTimeout:  m.config.Server.ReadTimeout,
		WriteTimeout: m.config.Server.WriteTimeout,
		IdleTimeout:  m.config.Server.IdleTimeout,
		MaxBodyBytes: m.config.Server.MaxBodyBytes,
		Logger:       m.logger,
	})
}

// CredentialSnapshot returns an opaque, immutable geminiweb snapshot. Only
// geminiweb code can materialize its secret fields into reverse HTTP headers.
func (m *Module) CredentialSnapshot(accountID string) (*geminiweb.CredentialSnapshot, bool) {
	store, found := m.credentialStores[accountID]
	if !found {
		return nil, false
	}
	return store.Snapshot()
}

// SessionSnapshot exposes opaque reverse session state only to the later
// geminiweb provider wiring. Canonical/API packages cannot inspect its private
// fields.
func (m *Module) SessionSnapshot(accountID string) (*geminiweb.SessionSnapshot, bool) {
	session, found := m.sessions[accountID]
	if !found {
		return nil, false
	}
	return session.Snapshot()
}

// RefreshSession performs the concrete Gemini Web reverse bootstrap refresh
// used by the fixed model-refresh lifecycle. It never switches engines or
// providers.
func (m *Module) RefreshSession(ctx context.Context, accountID string) error {
	session, found := m.sessions[accountID]
	if !found {
		return &accounts.SelectionError{Code: domain.ErrorAccountUnavailable}
	}
	return session.Refresh(ctx)
}

// RefreshModels is the resolver's single-refresh-on-miss hook. Refreshing the
// account's Gemini Web session triggers its OnModels hook, which atomically
// repopulates the registry from fresh reverse bootstrap data.
func (m *Module) RefreshModels(ctx context.Context, accountID string) error {
	return m.RefreshSession(ctx, accountID)
}

// ProbeCapabilities dispatches only to the concrete Gemini Web reverse probe
// bound to the selected account. It cannot route to another inference engine.
func (m *Module) ProbeCapabilities(ctx context.Context, accountID, modelID string, requirements models.Requirements) (models.ProbeResult, error) {
	prober, found := m.modelProbers[accountID]
	if !found {
		return models.ProbeResult{}, &models.ResolutionError{Code: domain.ErrorAccountUnavailable}
	}
	return prober.ProbeCapabilities(ctx, accountID, modelID, requirements)
}

// Close stops all account session refresh loops. It is safe to call more than
// once because each SessionManager owns an idempotent close operation.
func (m *Module) Close() {
	if m.runtimeService != nil {
		m.runtimeService.Close()
	}
	for _, accountID := range m.configuredAccountIDs() {
		m.sessions[accountID].Close()
	}
}

func temporaryCredentialAccount(cfg config.Config) string {
	if !cfg.TemporaryClient.Enabled {
		return ""
	}
	return cfg.TemporaryClient.AccountID
}

func temporaryCredentialTTL(cfg config.Config) time.Duration {
	if !cfg.TemporaryClient.Enabled {
		return 0
	}
	return time.Duration(cfg.TemporaryClient.TTLSeconds) * time.Second
}

func (m *Module) loadCredential(accountID string) (*geminiweb.CredentialSnapshot, error) {
	store, found := m.credentialStores[accountID]
	if !found {
		return nil, &accounts.SelectionError{Code: domain.ErrorAccountUnavailable}
	}
	snapshot, err := store.Load()
	account, accountFound := m.accountPool.Get(accountID)
	if err != nil {
		if accountFound {
			account.MarkUnhealthy(domain.ErrorCredentialExpired, time.Now())
		}
		return nil, err
	}
	if accountFound {
		account.MarkInitializing(time.Now())
	}
	return snapshot, nil
}

func (m *Module) configuredAccountIDs() []string {
	accountIDs := make([]string, 0, len(m.credentialStores))
	for accountID := range m.credentialStores {
		accountIDs = append(accountIDs, accountID)
	}
	sort.Strings(accountIDs)
	return accountIDs
}

func observeAccountMetrics(metrics *observability.Metrics, pool *accounts.Pool) {
	if metrics == nil || pool == nil {
		return
	}
	now := time.Now()
	metrics.ObserveAccountHealth(pool.Summaries(now), pool.MaximumCooldownRemaining(now))
}

func sessionErrorCode(err error) domain.ErrorCode {
	var sessionErr *geminiweb.SessionError
	if errors.As(err, &sessionErr) && sessionErr.Code != "" {
		return sessionErr.Code
	}
	return domain.ErrorSessionBootstrapFailed
}
