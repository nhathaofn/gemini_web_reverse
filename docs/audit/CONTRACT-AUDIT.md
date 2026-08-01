# Canonical Contract Audit

## Route matrix

| Route | Expected path | Actual path | Missing/extra processing | Status |
|---|---|---|---|---|
| POST | `/internal/v1/generate` | `Routes.generate -> Service.Generate` | JSON/body/DTO validation, inference auth, concrete runtime call | EXACT_MATCH |
| POST | `/internal/v1/generate/stream` | `Routes.stream -> Service.Stream -> SSE flush` | preflight before HTTP commit; no fabricated terminal | EXACT_MATCH |
| POST | `/internal/v1/requests/{request_id}/cancel` | `Routes.cancel -> Service.Cancel` | active stream context only; registry is active before `response.started` | EXACT_MATCH (F-009 corrected) |
| GET | `/internal/v1/models` | `Routes.models -> Service.Models` | fixed engine/model summaries; no provider selector | EXACT_MATCH |
| GET | `/internal/v1/accounts` | `Routes.accounts -> Service.Accounts` | redacted account summaries only | EXACT_MATCH |
| GET | `/internal/v1/health/live` | `Routes.healthLive` | deliberately unauthenticated liveness per contract | EXACT_MATCH |
| GET | `/internal/v1/health/ready` | `Routes.healthReady -> Service.Ready` | profile/ready reverse-account check | EXACT_MATCH |
| GET | `/internal/v1/health/providers` | `Routes.healthProviders -> Service` | fixed reverse-only provider health | EXACT_MATCH |
| POST | `/internal/v1/admin/accounts/{account_id}/refresh` | `Routes.refresh -> Service.RefreshAccount` | separate admin token and account-local reverse refresh | EXACT_MATCH |
| POST | `/internal/v1/admin/accounts/{account_id}/reload-credentials` | `Routes.reloadCredentials -> Service.ReloadCredentials` | separate admin token and account-local credential reload | EXACT_MATCH |

Evidence: `internal/api/internal/routes.go:64-143`,
`internal/api/internal/auth.go:54-100`, and `api/internal-v1.openapi.yaml:15-285`.

## Schema and semantic results

Current resolution: F-002 is closed by early typed rejection of unsupported
canonical options before account/model selection, while F-003 remains
`BLOCKED_PENDING_DECISION` because no reviewed private response-ID or
finish-reason position is available.

| Requirement | Expected | Actual | Implementation evidence | Test evidence | Status | Severity |
|---|---|---|---|---|---|---|
| Fixed engine | sole `gemini_web_reverse` | fixed in domain/API responses | `internal/domain/response.go:5-10` | contract/full suite pass | EXACT_MATCH | INFORMATIONAL |
| No provider/credential request field | absent from canonical request | explicit DTO has none; credential-like metadata variants now reject | `internal/domain/request.go:35-45,132-160` | fresh domain/full suite pass | VERIFIED (F-001 corrected) | INFORMATIONAL |
| CP-001 tools | optional name/description/input schema only | present, strict runtime flow | `internal/domain/tool.go`; proposal CP-001 | domain/geminiweb/runtime/full suite pass | EXACT_MATCH | INFORMATIONAL |
| Exact model | exact success or `model_not_available` | resolver does no substitution | `internal/models/resolver.go:145-180` | models/runtime/full suite pass | EXACT_MATCH | INFORMATIONAL |
| Canonical options | accepted contract fields have one consistent selector/resolver/builder meaning | reverse-unsupported options fail typed before selection; policy selectors and exact model remain unchanged | `internal/runtime/generate.go`; `internal/runtime/stream.go`; `internal/geminiweb/request_builder.go`; `docs/audit/OPTION-SUPPORT-MATRIX.md` | focused runtime/builder/integration/full suites pass | VERIFIED (F-002 resolved) | HIGH |
| Conversation state | account/conversation/response/choice model fields | only reviewed conversation/choice facts are populated; response ID awaits evidence | `internal/runtime/generate.go`; CP-002/PP-001 | decoder/runtime/full suite pass for supported fields | BLOCKED_PENDING_DECISION | HIGH |
| Terminal finish reason | canonical completed event can carry upstream reason | no upstream finish-reason fact is fabricated | `internal/runtime/stream.go`; CP-002/PP-001 | decoder/runtime/full suite pass for supported fields | BLOCKED_PENDING_DECISION | HIGH |

No unapproved route, DTO field, event type, error code, provider selector, public
compatibility endpoint, or engine alternative was found.
