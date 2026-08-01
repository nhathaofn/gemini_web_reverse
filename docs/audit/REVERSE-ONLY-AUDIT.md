# Reverse-Only Audit

| Check | Evidence | Static status |
|---|---|---|
| One engine | `internal/domain/response.go:5-10`; `internal/config/config.go:6-10` | EXACT_MATCH |
| One concrete provider | `internal/runtime/service.go:20-51`; `internal/geminiweb/provider.go:15-25` | EXACT_MATCH |
| No official Gemini/Vertex SDK/host in production | `go.mod`; production scan; `transport.go:16-23` | EXACT_MATCH |
| No OpenAI/Anthropic/local provider/router/plugin | source/config/route scan | EXACT_MATCH |
| No browser automation | dependency/import scan | EXACT_MATCH |
| Cookie only at reverse boundary | `client.go:74-82`; `transport.go:189-213`; `domain/request.go:132-160` | VERIFIED after F-001 correction |
| No anonymous alternate inference route | `api/internal/routes.go:64-143` | EXACT_MATCH |
| Exact model has no silent substitution | `models/resolver.go:145-180` | EXACT_MATCH |
| Stream is actual upstream byte stream | `provider_stream.go:34-37,161-234` | EXACT_MATCH |
| No runtime tool execution | `internal/geminiweb/tool_*.go`; source scan | EXACT_MATCH |

The checks include source, imports, config, routes, CI, Docker/Compose and
Kubernetes manifests. Git-Bash executed both shell scans successfully and
`go test ./tests/reverse_only/...` passed.

No `ProviderFactory`, `ProviderRegistry`, `ProviderPlugin`, `MultiProviderRouter`,
`EngineFactory`, official-provider class, or browser/DOM automation production
component was found.

F-002 preflight is also reverse-only: unsupported canonical options return a
typed canonical error before account/model selection and cannot trigger a
fallback. The full repository and both scanner scripts passed. This audit is
static for deployed egress; it does not claim live Cilium enforcement or live
credential smoke.
