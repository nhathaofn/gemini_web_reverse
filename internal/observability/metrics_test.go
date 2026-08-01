package observability

import (
	"strings"
	"testing"
	"time"

	"gemini-web-runtime/internal/domain"
)

func TestMetricsAggregateOnlySafeFixedVocabulary(t *testing.T) {
	metrics := NewMetrics()
	metrics.BeginRequest(false)
	metrics.EndRequest(false, 2*time.Second, "")
	metrics.BeginRequest(true)
	metrics.ObserveStreamFirstEvent(100 * time.Millisecond)
	metrics.ObserveStreamFirstText(200 * time.Millisecond)
	metrics.EndRequest(true, time.Second, domain.ErrorToolParseFailed)
	metrics.ObserveUpstreamDuration(500 * time.Millisecond)
	metrics.ObserveAccountHealth([]domain.AccountSummary{{ID: "operator-private-id", Status: domain.AccountCooldown}}, 30*time.Second)
	metrics.ObserveSessionRefresh(true)
	metrics.ObserveSessionRefresh(false)
	metrics.ObserveCookieRotation()
	metrics.ObserveModelDiscovery()
	metrics.ObserveModelResolution(true)
	metrics.ObserveModelResolution(false)
	metrics.ObserveUploadBytes(42)
	metrics.ObserveMediaFetch(true)
	metrics.ObserveMediaFetch(false)

	snapshot := metrics.Snapshot()
	if snapshot.RequestsTotal != 2 || snapshot.RequestsSucceeded != 1 || snapshot.RequestsFailed != 1 || snapshot.ToolParseFailures != 1 {
		t.Fatalf("snapshot request totals = %#v", snapshot)
	}
	if snapshot.ActiveRequests != 0 || snapshot.ActiveStreams != 0 || snapshot.AccountHealth[domain.AccountCooldown] != 1 || snapshot.AccountCooldownSeconds != 30 || snapshot.UploadBytes != 42 {
		t.Fatalf("snapshot gauges = %#v", snapshot)
	}
	text := metrics.PrometheusText()
	for _, name := range []string{
		MetricRequestsTotal, MetricRequestDurationSeconds, MetricUpstreamDurationSeconds,
		MetricStreamFirstEventSeconds, MetricStreamFirstTextSeconds, MetricActiveRequests,
		MetricActiveStreams, MetricAccountHealth, MetricAccountCooldownSeconds,
		MetricSessionRefreshTotal, MetricCookieRotationTotal, MetricModelDiscoveryTotal,
		MetricModelResolutionTotal, MetricProtocolDecodeErrorsTotal, MetricUpstreamErrorsTotal,
		MetricUploadBytesTotal, MetricMediaFetchTotal, MetricToolParseFailuresTotal,
		MetricForbiddenFallbackAttemptsTotal,
	} {
		if !strings.Contains(text, name) {
			t.Fatalf("Prometheus text missing %q: %s", name, text)
		}
	}
	if strings.Contains(text, "operator-private-id") {
		t.Fatalf("metric output leaked account identifier: %s", text)
	}
}
