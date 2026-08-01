# Production Wiring Audit

## Non-stream proof

| Stage | Evidence | Status |
|---|---|---|
| POST route and body/DTO validation | `internal/api/internal/routes.go:68-75`; `generate.go:15-38` | EXACT_MATCH |
| Service authentication | `internal/app/module.go:305-334`; `internal/api/internal/auth.go:54-100` | EXACT_MATCH |
| Option preflight | `internal/runtime/generate.go`; `internal/runtime/stream.go`; `internal/geminiweb/request_builder.go` | EXACT_MATCH (F-002 resolved before account/model selection) |
| Account selector and semaphore | `internal/runtime/generate.go:59-73`; `internal/accounts/selector.go:38-113` | EXACT_MATCH |
| Model resolver | `internal/runtime/generate.go:75-82`; `internal/models/resolver.go:85-180` | EXACT_MATCH |
| Attachment preparation / builder | `internal/geminiweb/provider.go:95-103`; `request_builder.go:39-146`; `domain/content.go:111-123` | EXACT_MATCH; unsupported options fail in preflight |
| Reverse transport | `internal/geminiweb/transport.go:111-175` | EXACT_MATCH |
| Response decoder / canonical response | `provider.go:108-128`; `runtime/generate.go:91-151`; `internal/domain/conversation.go:5-15` | EXACT_MATCH under F-003 optional/omit-only contract; no unproven decoder index |
| Release/health/metrics | state updates in `runtime/generate.go:84-89` | EXACT_MATCH |

## Stream proof

`Routes.stream` validates before committing SSE (`internal/api/internal/stream.go:15-59`),
then `Service.Stream` registers its cancellable request context before emitting
`response.started` (`internal/runtime/stream.go:68-82`; F-009 corrected).
`GeminiWebReverseProvider.Stream` directly reads `response.Body` with
`consumeReverseStream` (`internal/geminiweb/provider_stream.go:34-137,161-234`),
and the HTTP route flushes every serialized event (`internal/api/internal/stream.go:105-119`).

## Component matrix

| Component | Required | Production-used | Extra abstraction | Duplicate | Status |
|---|---|---:|---|---|---|
| `internal/api` facade | Go visibility boundary for P09 composition | yes | aliases/constructors only; no request construction | no | ALLOWED_IMPLEMENTATION_DETAIL |
| `internal/api/internal.Routes` | P05/P06/P09 internal API | yes | fixed routes only | no | EXACT_MATCH |
| `runtime.Service` | P05/P06 orchestration | yes | no provider interface | no | EXACT_MATCH |
| `requestRegistry` | P06 cancellation | yes | request ID -> cancel only; no provider/history state | no | EXACT_MATCH (F-009 corrected) |
| account pool/selector | P02 selection and sticky state | yes | account policy only | no | EXACT_MATCH |
| registry/resolver/probe | P04 model decision | yes | account-scoped reverse-only helpers | no | EXACT_MATCH |
| `GeminiWebReverseProvider` | sole inference engine | yes | account map is a binding, not a registry/factory | no | EXACT_MATCH |
| client/session/transport | P03 reverse boundary | yes | test RoundTripper seam only | no | EXACT_MATCH |
| protocol profile | P03 private protocol boundary | yes | fixed `Current`, no runtime profile/provider selection | no | EXACT_MATCH |
| upload/media helpers | P07 media path | yes | internal reverse-only helper | no | EXACT_MATCH |
| tool parser/schema | CP-001 | yes | strict internal helper | no executor | EXACT_MATCH |
| observability logger/metrics | P10 safe operations | yes | no payload/credential boundary crossing | no | EXACT_MATCH |
| reverse-only guard/scripts | P00/P12 negative enforcement | yes | no inference behavior | no | EXACT_MATCH |
| config keys in F-005 | documented | yes | validated and connected to production behavior | config/app/runtime/integration tests | EXACT_MATCH (F-005 resolved) |
