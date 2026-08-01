package observability

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"gemini-web-runtime/internal/domain"
)

const (
	MetricRequestsTotal                  = "gwr_requests_total"
	MetricRequestDurationSeconds         = "gwr_request_duration_seconds"
	MetricUpstreamDurationSeconds        = "gwr_upstream_duration_seconds"
	MetricStreamFirstEventSeconds        = "gwr_stream_first_event_seconds"
	MetricStreamFirstTextSeconds         = "gwr_stream_first_text_seconds"
	MetricActiveRequests                 = "gwr_active_requests"
	MetricActiveStreams                  = "gwr_active_streams"
	MetricAccountHealth                  = "gwr_account_health"
	MetricAccountCooldownSeconds         = "gwr_account_cooldown_seconds"
	MetricSessionRefreshTotal            = "gwr_session_refresh_total"
	MetricCookieRotationTotal            = "gwr_cookie_rotation_total"
	MetricModelDiscoveryTotal            = "gwr_model_discovery_total"
	MetricModelResolutionTotal           = "gwr_model_resolution_total"
	MetricProtocolDecodeErrorsTotal      = "gwr_protocol_decode_errors_total"
	MetricUpstreamErrorsTotal            = "gwr_upstream_errors_total"
	MetricUploadBytesTotal               = "gwr_upload_bytes_total"
	MetricMediaFetchTotal                = "gwr_media_fetch_total"
	MetricToolParseFailuresTotal         = "gwr_tool_parse_failures_total"
	MetricForbiddenFallbackAttemptsTotal = "gwr_forbidden_fallback_attempts_total"
)

var metricAccountStatuses = []domain.AccountStatus{
	domain.AccountInitializing,
	domain.AccountReady,
	domain.AccountDegraded,
	domain.AccountUnhealthy,
	domain.AccountCooldown,
}

// HistogramSnapshot is a bounded aggregate with no request, user, prompt, or
// account identifier label.
type HistogramSnapshot struct {
	Count      uint64
	SumSeconds float64
}

// MetricsSnapshot exposes only aggregated numeric state. It intentionally has
// no raw labels, paths, headers, account IDs, model IDs, credentials, traces,
// request IDs, or content.
type MetricsSnapshot struct {
	RequestsTotal             uint64
	RequestsSucceeded         uint64
	RequestsFailed            uint64
	RequestDuration           HistogramSnapshot
	UpstreamDuration          HistogramSnapshot
	StreamFirstEvent          HistogramSnapshot
	StreamFirstText           HistogramSnapshot
	ActiveRequests            int
	ActiveStreams             int
	AccountHealth             map[domain.AccountStatus]int
	AccountCooldownSeconds    float64
	SessionRefreshSucceeded   uint64
	SessionRefreshFailed      uint64
	CookieRotations           uint64
	ModelDiscoveries          uint64
	ModelResolutionSucceeded  uint64
	ModelResolutionFailed     uint64
	ProtocolDecodeErrors      uint64
	UpstreamErrors            uint64
	UploadBytes               uint64
	MediaFetchSucceeded       uint64
	MediaFetchFailed          uint64
	ToolParseFailures         uint64
	ForbiddenFallbackAttempts uint64
}

// Metrics is a fixed in-process reverse-runtime metric set. It is not a
// generic registry and accepts no caller-provided labels, avoiding accidental
// PII or secret labels. PrometheusText is intentionally a pull-format helper;
// no additional HTTP route is introduced by this package.
type Metrics struct {
	mu sync.Mutex

	requestsTotal     uint64
	requestsSucceeded uint64
	requestsFailed    uint64
	requestDuration   HistogramSnapshot
	upstreamDuration  HistogramSnapshot
	streamFirstEvent  HistogramSnapshot
	streamFirstText   HistogramSnapshot
	activeRequests    int
	activeStreams     int
	accountHealth     map[domain.AccountStatus]int
	cooldownSeconds   float64

	sessionRefreshSucceeded  uint64
	sessionRefreshFailed     uint64
	cookieRotations          uint64
	modelDiscoveries         uint64
	modelResolutionSucceeded uint64
	modelResolutionFailed    uint64
	protocolDecodeErrors     uint64
	upstreamErrors           uint64
	uploadBytes              uint64
	mediaFetchSucceeded      uint64
	mediaFetchFailed         uint64
	toolParseFailures        uint64
}

func NewMetrics() *Metrics {
	metric := &Metrics{accountHealth: make(map[domain.AccountStatus]int, len(metricAccountStatuses))}
	for _, status := range metricAccountStatuses {
		metric.accountHealth[status] = 0
	}
	return metric
}

func (m *Metrics) BeginRequest(stream bool) {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.activeRequests++
	if stream {
		m.activeStreams++
	}
	m.mu.Unlock()
}

func (m *Metrics) EndRequest(stream bool, duration time.Duration, code domain.ErrorCode) {
	if m == nil {
		return
	}
	m.mu.Lock()
	if m.activeRequests > 0 {
		m.activeRequests--
	}
	if stream && m.activeStreams > 0 {
		m.activeStreams--
	}
	m.requestsTotal++
	if code == "" {
		m.requestsSucceeded++
	} else {
		m.requestsFailed++
		m.observeErrorLocked(code)
	}
	observeHistogram(&m.requestDuration, duration)
	m.mu.Unlock()
}

func (m *Metrics) ObserveUpstreamDuration(duration time.Duration) {
	if m == nil {
		return
	}
	m.mu.Lock()
	observeHistogram(&m.upstreamDuration, duration)
	m.mu.Unlock()
}

func (m *Metrics) ObserveStreamFirstEvent(duration time.Duration) {
	if m == nil {
		return
	}
	m.mu.Lock()
	observeHistogram(&m.streamFirstEvent, duration)
	m.mu.Unlock()
}

func (m *Metrics) ObserveStreamFirstText(duration time.Duration) {
	if m == nil {
		return
	}
	m.mu.Lock()
	observeHistogram(&m.streamFirstText, duration)
	m.mu.Unlock()
}

func (m *Metrics) ObserveAccountHealth(summaries []domain.AccountSummary, maxCooldown time.Duration) {
	if m == nil {
		return
	}
	m.mu.Lock()
	for _, status := range metricAccountStatuses {
		m.accountHealth[status] = 0
	}
	for _, summary := range summaries {
		if summary.Status.IsKnown() {
			m.accountHealth[summary.Status]++
		}
	}
	if maxCooldown < 0 {
		maxCooldown = 0
	}
	m.cooldownSeconds = maxCooldown.Seconds()
	m.mu.Unlock()
}

func (m *Metrics) ObserveSessionRefresh(success bool) {
	if m == nil {
		return
	}
	m.mu.Lock()
	if success {
		m.sessionRefreshSucceeded++
	} else {
		m.sessionRefreshFailed++
	}
	m.mu.Unlock()
}

func (m *Metrics) ObserveCookieRotation() {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.cookieRotations++
	m.mu.Unlock()
}

func (m *Metrics) ObserveModelDiscovery() {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.modelDiscoveries++
	m.mu.Unlock()
}

func (m *Metrics) ObserveModelResolution(success bool) {
	if m == nil {
		return
	}
	m.mu.Lock()
	if success {
		m.modelResolutionSucceeded++
	} else {
		m.modelResolutionFailed++
	}
	m.mu.Unlock()
}

func (m *Metrics) ObserveUploadBytes(bytes int64) {
	if m == nil || bytes <= 0 {
		return
	}
	m.mu.Lock()
	m.uploadBytes += uint64(bytes)
	m.mu.Unlock()
}

func (m *Metrics) ObserveMediaFetch(success bool) {
	if m == nil {
		return
	}
	m.mu.Lock()
	if success {
		m.mediaFetchSucceeded++
	} else {
		m.mediaFetchFailed++
	}
	m.mu.Unlock()
}

func (m *Metrics) Snapshot() MetricsSnapshot {
	if m == nil {
		return MetricsSnapshot{AccountHealth: map[domain.AccountStatus]int{}}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	health := make(map[domain.AccountStatus]int, len(metricAccountStatuses))
	for _, status := range metricAccountStatuses {
		health[status] = m.accountHealth[status]
	}
	return MetricsSnapshot{
		RequestsTotal:             m.requestsTotal,
		RequestsSucceeded:         m.requestsSucceeded,
		RequestsFailed:            m.requestsFailed,
		RequestDuration:           m.requestDuration,
		UpstreamDuration:          m.upstreamDuration,
		StreamFirstEvent:          m.streamFirstEvent,
		StreamFirstText:           m.streamFirstText,
		ActiveRequests:            m.activeRequests,
		ActiveStreams:             m.activeStreams,
		AccountHealth:             health,
		AccountCooldownSeconds:    m.cooldownSeconds,
		SessionRefreshSucceeded:   m.sessionRefreshSucceeded,
		SessionRefreshFailed:      m.sessionRefreshFailed,
		CookieRotations:           m.cookieRotations,
		ModelDiscoveries:          m.modelDiscoveries,
		ModelResolutionSucceeded:  m.modelResolutionSucceeded,
		ModelResolutionFailed:     m.modelResolutionFailed,
		ProtocolDecodeErrors:      m.protocolDecodeErrors,
		UpstreamErrors:            m.upstreamErrors,
		UploadBytes:               m.uploadBytes,
		MediaFetchSucceeded:       m.mediaFetchSucceeded,
		MediaFetchFailed:          m.mediaFetchFailed,
		ToolParseFailures:         m.toolParseFailures,
		ForbiddenFallbackAttempts: 0,
	}
}

// PrometheusText renders the stable fixed metric vocabulary without exposing
// an HTTP endpoint or accepting dynamic labels. The cooldown gauge is the
// maximum remaining cooldown over redacted account summaries.
func (m *Metrics) PrometheusText() string {
	snapshot := m.Snapshot()
	var output strings.Builder
	fmt.Fprintf(&output, "%s{outcome=\"success\"} %d\n", MetricRequestsTotal, snapshot.RequestsSucceeded)
	fmt.Fprintf(&output, "%s{outcome=\"failure\"} %d\n", MetricRequestsTotal, snapshot.RequestsFailed)
	fmt.Fprintf(&output, "%s_count %d\n%s_sum %g\n", MetricRequestDurationSeconds, snapshot.RequestDuration.Count, MetricRequestDurationSeconds, snapshot.RequestDuration.SumSeconds)
	fmt.Fprintf(&output, "%s_count %d\n%s_sum %g\n", MetricUpstreamDurationSeconds, snapshot.UpstreamDuration.Count, MetricUpstreamDurationSeconds, snapshot.UpstreamDuration.SumSeconds)
	fmt.Fprintf(&output, "%s_count %d\n%s_sum %g\n", MetricStreamFirstEventSeconds, snapshot.StreamFirstEvent.Count, MetricStreamFirstEventSeconds, snapshot.StreamFirstEvent.SumSeconds)
	fmt.Fprintf(&output, "%s_count %d\n%s_sum %g\n", MetricStreamFirstTextSeconds, snapshot.StreamFirstText.Count, MetricStreamFirstTextSeconds, snapshot.StreamFirstText.SumSeconds)
	fmt.Fprintf(&output, "%s %d\n%s %d\n", MetricActiveRequests, snapshot.ActiveRequests, MetricActiveStreams, snapshot.ActiveStreams)
	for _, status := range metricAccountStatuses {
		fmt.Fprintf(&output, "%s{status=\"%s\"} %d\n", MetricAccountHealth, status, snapshot.AccountHealth[status])
	}
	fmt.Fprintf(&output, "%s %g\n", MetricAccountCooldownSeconds, snapshot.AccountCooldownSeconds)
	fmt.Fprintf(&output, "%s{outcome=\"success\"} %d\n%s{outcome=\"failure\"} %d\n", MetricSessionRefreshTotal, snapshot.SessionRefreshSucceeded, MetricSessionRefreshTotal, snapshot.SessionRefreshFailed)
	fmt.Fprintf(&output, "%s %d\n%s %d\n", MetricCookieRotationTotal, snapshot.CookieRotations, MetricModelDiscoveryTotal, snapshot.ModelDiscoveries)
	fmt.Fprintf(&output, "%s{outcome=\"success\"} %d\n%s{outcome=\"failure\"} %d\n", MetricModelResolutionTotal, snapshot.ModelResolutionSucceeded, MetricModelResolutionTotal, snapshot.ModelResolutionFailed)
	fmt.Fprintf(&output, "%s %d\n%s %d\n%s %d\n%s{outcome=\"success\"} %d\n%s{outcome=\"failure\"} %d\n%s %d\n%s %d\n", MetricProtocolDecodeErrorsTotal, snapshot.ProtocolDecodeErrors, MetricUpstreamErrorsTotal, snapshot.UpstreamErrors, MetricUploadBytesTotal, snapshot.UploadBytes, MetricMediaFetchTotal, snapshot.MediaFetchSucceeded, MetricMediaFetchTotal, snapshot.MediaFetchFailed, MetricToolParseFailuresTotal, snapshot.ToolParseFailures, MetricForbiddenFallbackAttemptsTotal, snapshot.ForbiddenFallbackAttempts)
	return output.String()
}

func (m *Metrics) observeErrorLocked(code domain.ErrorCode) {
	switch code {
	case domain.ErrorUpstreamProtocolChanged, domain.ErrorStreamDecodeFailed:
		m.protocolDecodeErrors++
	}
	switch code {
	case domain.ErrorAuthenticationFailed,
		domain.ErrorCredentialExpired,
		domain.ErrorSessionBootstrapFailed,
		domain.ErrorSessionRefreshFailed,
		domain.ErrorUpstreamRateLimited,
		domain.ErrorUpstreamForbidden,
		domain.ErrorUpstreamProtocolChanged,
		domain.ErrorUpstreamTimeout,
		domain.ErrorStreamDecodeFailed,
		domain.ErrorUploadFailed,
		domain.ErrorMediaFetchFailed:
		m.upstreamErrors++
	}
	if code == domain.ErrorToolParseFailed {
		m.toolParseFailures++
	}
	if code == domain.ErrorMediaFetchFailed {
		m.mediaFetchFailed++
	}
}

func observeHistogram(histogram *HistogramSnapshot, duration time.Duration) {
	if histogram == nil {
		return
	}
	if duration < 0 {
		duration = 0
	}
	histogram.Count++
	histogram.SumSeconds += duration.Seconds()
}
