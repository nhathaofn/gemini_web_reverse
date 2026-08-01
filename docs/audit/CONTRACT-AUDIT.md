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
canonical options before account/model selection. F-003 is resolved through
the owner-approved no-invention clarification: `response_id` and
`finish_reason` are optional and omitted when no verified upstream value is
available. No private response position was added.

| Requirement | Expected | Actual | Implementation evidence | Test evidence | Status | Severity |
|---|---|---|---|---|---|---|
| Fixed engine | sole `gemini_web_reverse` | fixed in domain/API responses | `internal/domain/response.go:5-10` | contract/full suite pass | EXACT_MATCH | INFORMATIONAL |
| No provider/credential request field | absent from canonical request | explicit DTO has none; credential-like metadata variants now reject | `internal/domain/request.go:35-45,132-160` | fresh domain/full suite pass | VERIFIED (F-001 corrected) | INFORMATIONAL |
| CP-001 tools | optional name/description/input schema only | present, strict runtime flow | `internal/domain/tool.go`; proposal CP-001 | domain/geminiweb/runtime/full suite pass | EXACT_MATCH | INFORMATIONAL |
| Exact model | exact success or `model_not_available` | resolver does no substitution | `internal/models/resolver.go:145-180` | models/runtime/full suite pass | EXACT_MATCH | INFORMATIONAL |
| Canonical options | accepted contract fields have one consistent selector/resolver/builder meaning | reverse-unsupported options fail typed before selection; policy selectors and exact model remain unchanged | `internal/runtime/generate.go`; `internal/runtime/stream.go`; `internal/geminiweb/request_builder.go`; `docs/audit/OPTION-SUPPORT-MATRIX.md` | focused runtime/builder/integration/full suites pass | VERIFIED (F-002 resolved) | HIGH |
| Conversation state | account/conversation/response/choice model fields | only verified upstream response IDs are populated; unavailable response ID is omitted | `internal/domain/conversation.go:5-15`; `internal/runtime/generate.go:132-141`; `docs/workbench/CONTRACT-CHANGE-PROPOSALS.md:55-185` | `internal/domain/optional_fields_test.go:9-124`; `internal/runtime/generate_test.go:50-94`; full suite PASS | VERIFIED (F-003 resolved) | HIGH |
| Terminal finish reason | canonical completed event can carry upstream reason | verified reason is optional; current stream fixture omits it and terminality remains event-type based | `internal/domain/event.go:20-38`; `internal/runtime/stream.go:180-184`; `docs/workbench/CONTRACT-CHANGE-PROPOSALS.md:113-145` | `internal/domain/optional_fields_test.go:9-124`; `internal/runtime/stream_test.go:13-52`; full suite PASS | VERIFIED (F-003 resolved) | HIGH |

No unapproved route, DTO field, event type, error code, provider selector, public
compatibility endpoint, or engine alternative was found.
