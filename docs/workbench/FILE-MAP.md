# File Map

Phase ownership rows below preserve the implementation plan and source
inheritance history. Any "deferred execution" wording is historical; the
current execution result is recorded in `TASK-LEDGER.md` and
`docs/audit/TEST-VERIFICATION.md`.

## Phase 2 ownership and wiring

| File | Task | Responsibility | Production-path relationship |
|---|---|---|---|
| `internal/geminiweb/credential.go` | P02-T01 | Credential parsing, normalization, immutable snapshot | Read by account-bound reverse transport in Phase 3. |
| `internal/geminiweb/cookie_store.go` | P02-T01 | Permission-safe file load and atomic mtime reload | Supplies request-stable credential snapshots. |
| `internal/geminiweb/sapisid.go` | P02-T01 | SAPISID extraction and request-time authorization hash | Used only by Gemini Web transport in Phase 3. |
| `internal/observability/redact.go` | P02-T01 | Header/value-safe redaction | Used by all logging/API observability paths later. |
| `internal/domain/account.go` | P02-T02 | Account health and redacted summary domain types | Consumed by account pool and API routes. |
| `internal/accounts/health.go` | P02-T02 | State transitions and eligibility | Used by selector and readiness. |
| `internal/accounts/cooldown.go` | P02-T02 | Backoff/cooldown state | Used by selector and reverse error handling. |
| `internal/accounts/limiter.go` | P02-T02 | Per-account semaphore | Acquired by runtime service before reverse calls. |
| `internal/accounts/pool.go` | P02-T03 | Account registry and snapshot ownership | Runtime service selects from it. |
| `internal/accounts/selector.go` | P02-T03 | Sticky/exact/auto deterministic selection | Runtime service selects before model resolution. |
| `internal/geminiweb/credential_test.go` | P02-T01 | Credential/reload regression | Deferred execution to Phase 12. |
| `internal/accounts/*_test.go` | P02-T02/T03 | State/selector regression | Deferred execution to Phase 12. |

Implemented composition wiring: `internal/app/module.go` constructs the pool
from enabled account configuration, constructs one opaque credential store per
account, loads snapshots during startup, and keeps each account
`initializing` until Phase 3 session bootstrap. Phase 9 invokes credential
reload only through the fixed runtime service and never exposes credential
material.

No Phase 2 component will independently initiate inference. Its output is
dependency input for the fixed `GeminiWebReverseProvider` production path.

## Phase 3 planned ownership

| File | Task | Responsibility |
|---|---|---|
| `internal/geminiweb/transport.go` | P03-T01 | Fixed-host direct HTTPS transport, header assembly, proxy, redirect policy |
| `internal/geminiweb/client.go` | P03-T01 | Account-bound credential/transport lifecycle facade |
| `internal/geminiweb/bootstrap.go` and `protocol/parser.go` | P03-T02 | Sanitized bootstrap extraction |
| `internal/geminiweb/session.go`, `session_refresh.go` | P03-T03 | Atomic session and safe refresh lifecycle |
| `internal/geminiweb/protocol/{profile,current,fields}.go` | P03-T04 | Named private protocol constants/profile |
| `internal/geminiweb/protocol/profile_test.go` | P03-T04 | Regression coverage for current profile facts and template isolation |
| `docs/PROTOCOL-PROFILES.md` | P03-T04 | Verified field provenance, fixture version, and profile-change process |

## Planned path completion

```text
internal route (P05/P06/P09)
  â†’ runtime service (P05)
  â†’ account selector (P02)
  â†’ model resolver (P04)
  â†’ GeminiWebReverseProvider (P05)
  â†’ reverse transport (P03)
  â†’ request builder (P05)
  â†’ response / stream decoder (P05/P06)
  â†’ canonical output (P05/P06)
```

## Phase 4 ownership

| File | Task | Responsibility | Production-path relationship |
|---|---|---|---|
| `internal/models/registry.go` | P04-T01 | Immutable per-account model facts and last-known-good snapshots | Published from Gemini Web session bootstrap hooks. |
| `internal/models/discovery.go` | P04-T01 | Bootstrap record normalization, dedupe, timestamps, entitlement evidence | Converts session-discovered records without a static source of truth. |
| `internal/models/capability.go` | P04-T01 | Request requirement and conservative capability inference | Used by resolver and account filtering. |
| `internal/models/resolver.go`, `scoring.go` | P04-T02 | Strict exact and deterministic policy resolution | Used after account selection in runtime service. |
| `internal/models/probe.go` and `internal/geminiweb/model_probe.go` | P04-T03 | Rate-limited reverse-only capability verification | Uses only the fixed Gemini Web client/session/transport. |

## Phase 5 ownership

| File | Task | Responsibility | Production-path relationship |
|---|---|---|---|
| `internal/geminiweb/request_builder.go`, `conversation.go` | P05-T01 | Canonical request/conversation conversion to profile v1 reverse request | Called only by concrete GeminiWebReverseProvider. |
| `internal/geminiweb/response_decoder.go` | P05-T02 | Non-stream `wrb.fr` response decoding | Converts private records to internal decoded facts. |
| `internal/geminiweb/provider.go` | P05-T03 | One concrete account-bound Gemini Web reverse generation call | Uses Client, SessionManager, builder, and decoder. |
| `internal/runtime/service.go`, `generate.go` | P05-T03 | Account selection, concurrency, model resolution, canonical response | Owns fixed production inference orchestration. |
| `internal/api/internal/generate.go`, `routes.go` | P05-T04 | Canonical non-stream internal route | Calls only `runtime.Service`; auth middleware is Phase 9. |
| `internal/geminiweb/{request_builder,conversation,response_decoder,provider}_test.go` | P05-T01..03 | Builder, continuation, response parse, and concrete-provider regression | Written alongside the implementation; execution is deferred to Phase 12. |
| `internal/runtime/generate_test.go`, `internal/api/internal/generate_test.go` | P05-T03/T04 | Production-path and canonical-route regression | Asserts direct reverse call count, fixed engine, resolved model/account, and no compatibility surface. |
| `fixtures/response/{non_stream_complete,malformed_record}.txt` | P05-T02 | Sanitized response-profile fixture coverage | No credential, cookie, account, or user content is retained. |

## Phase 6 planned ownership

| File | Task | Responsibility | Production-path relationship |
|---|---|---|---|
| `internal/geminiweb/stream_decoder.go`, `stream_state.go` | P06-T01 | Bounded byte framing, strict outer/inner record parse, cumulative candidate and delta state | Called only while the concrete reverse provider reads an upstream response body. |
| `internal/geminiweb/stream_decoder_test.go`, `stream_state_test.go`, `fixtures/stream/*` | P06-T01 | Sanitized split-record, anti-XSSI, multi-record, malformed, thought, and prefix fixtures | Verifies actual byte-framing semantics without network access. |
| `internal/geminiweb/provider.go`, `provider_stream.go` | P06-T02/T03 | Concrete incremental response-body reader and same-account retry guard | Reuses the fixed reverse transport; must not buffer into non-stream generation. |
| `internal/geminiweb/provider_stream_test.go`, `internal/runtime/stream_test.go` | P06-T02/T03 | Concrete byte-stream, canonical-event, retry-prefix, and terminal-event regression | Written with the production stream path; execution remains deferred to Phase 12. |
| `internal/app/module.go`, `internal/config/validate.go` | P06-T02/T04 | Bind configured stream idle timeout to each concrete provider and reject invalid duration values | Keeps stream timeout account-local and inside the existing reverse-only composition root. |
| `internal/runtime/stream.go` | P06-T02/T03 | Account/model path plus canonical event sequence and terminal error conversion | Emits directly to the route callback; no provider interface or router. |
| `internal/runtime/cancel.go`, `internal/api/internal/{stream,cancel}.go`, `routes.go` | P06-T04 | Active request registry, SSE encoding/flush, disconnect cancellation, exact stream/cancel paths | Extends only existing canonical internal API routes. |
| `internal/runtime/cancel_test.go`, `internal/api/internal/{stream,cancel}_test.go` | P06-T04 | Cancellation ownership, SSE framing/flush/heartbeat, exact stream and cancel route regression | Verifies no simulated event or fake cancellation success. |

## Phase 7 ownership

| File | Task | Responsibility | Production-path relationship |
|---|---|---|---|
| `internal/security/body_limit.go` | P07-T01/T02 | Bounded byte reads and decoded-size checks | Used before upload and while retrieving generated media; no truncation is ever treated as success. |
| `internal/security/ssrf.go`, `media_hosts.go` | P07-T01/T02 | Exact HTTPS/host validation and generated-media host policy | Validates every media URL and redirect hop before an authenticated request is constructed. |
| `internal/geminiweb/upload.go` | P07-T01 | Canonical inline-data validation/materialization and fixed content-push request | Called by the concrete account-bound provider before profile request construction. |
| `internal/geminiweb/media.go` | P07-T02 | Structured generated-media fetch, redirect/MIME/size validation, canonical media conversion | Called by the same concrete provider before non-stream response or stream event mapping. |
| `internal/geminiweb/provider.go`, `provider_stream.go` | P07-T01/T02 | Inserts uploaded file references before generate and guarded generated media before canonical output | Preserves the sole reverse provider and account/model binding. |
| `internal/runtime/{generate,stream}.go` | P07-T02 | Emits validated inline output and `media.generated` events only | Receives no private URL, cookie, or raw media metadata. |
| `internal/geminiweb/{upload,media}_test.go`, `internal/security/*_test.go`, `fixtures/{upload,media}/*` | P07-T01/T02 | Sanitized MIME/limit/upload/redirect/media regressions | Written with the concrete reverse path; execution remains deferred to Phase 12. |

## Phase 8 ownership

| File | Task | Responsibility | Production-path relationship |
|---|---|---|---|
| `internal/domain/{tool,request}.go`, `api/internal-v1.openapi.yaml` | P08-T01 | Approved CP-001 request surface, unique declarations, and no credential/provider additions | Internal API decoding remains canonical and rejects `tools` without request opt-in. |
| `internal/config/{config,validate}.go`, `internal/app/module.go` | P08-T02 | Disabled-by-default configuration and bounded limits | Only the composition root passes tool policy to the one runtime service. |
| `internal/geminiweb/{tool_emulation,tool_schema,tool_prompt,tool_parser}.go` | P08-T01 | Request-local allowlist/nonce, strict bounded schema, prompt encoder, and incremental envelope parser | Private prompt and parser state stay inside `geminiweb`; no registry, executor, or other provider is introduced. |
| `internal/geminiweb/{conversation,request_builder,provider,provider_stream}.go` | P08-T01/T02 | Historical call/result conversion and immutable plan propagation into the existing reverse request/retry path | The same plan is used for a concrete request and its same-account stream retries. |
| `internal/runtime/{generate,stream,service}.go`, `internal/domain/event.go`, `internal/models/capability.go` | P08-T02 | Preflight, non-stream conversion, real-delta parsing, safe failure metadata, event sequencing, and prompt-layer model eligibility | Valid calls become existing canonical parts/events only after the upstream reverse path; no native tool capability or execution is required. |
| `internal/{domain,geminiweb,runtime,models}/*tool*_test.go`, request/builder/conversation/event/contract tests | P08-T01/T02 | Contract, parser, schema, history, error, and real-stream wiring regressions | Written only; execution is deferred to Phase 12. |

## Phase 9 ownership

| File | Task | Responsibility | Production-path relationship |
|---|---|---|---|
| `internal/api/internal/server.go`, `internal/app/lifecycle.go`, `cmd/runtime/main.go` | P09-T01 | Fixed listener, generated request ID, bounds/timeouts, process shutdown | Wraps the canonical handler only; it cannot construct a reverse request or add CORS. |
| `internal/security/service_token.go`, `internal/api/internal/auth.go` | P09-T02 | Digest-only backend token loading and scope enforcement | Separates inference/admin access before routes; does not authenticate to Gemini Web. |
| `internal/models/resolver.go`, `internal/runtime/service.go`, `internal/geminiweb/provider.go` | P09-T03 | Safe model/account summaries and same-account maintenance | Runtime retains the only concrete provider type and returns only canonical/redacted state. |
| `internal/api/internal/{models,accounts,health}.go`, `routes.go` | P09-T03/T04 | Fixed operational/admin/health endpoints | API sees only `runtime.Service` and domain-safe response values. |
| `internal/api/facade.go` | P09-T01 correction found in P12 | Delivery-only Go visibility facade | Re-exports only the fixed API constructors/types to the composition root; does not construct a Gemini request or select a provider. |
| `internal/geminiweb/health.go` | P09-T04 | Boolean active-profile validation | Keeps all private protocol details inside `geminiweb/protocol`. |
| `internal/{api/internal,app,security,runtime,models}/*_test.go` additions | P09-T01..04 | Lifecycle/auth/redaction/health regression coverage | Written only; execution deferred to Phase 12. |



## Phase 10 ownership

| File | Task | Responsibility | Production-path relationship |
|---|---|---|---|
| internal/observability/logger.go, redact.go, runtime_safety.go | P10-T01 | Typed safe JSON records, sensitive-field redaction, production diagnostic suppression | Receives only fixed correlation/operational facts from app/runtime/API; cannot receive a payload or credential snapshot. |
| internal/observability/metrics.go | P10-T02 | Fixed in-process reverse-runtime metric aggregate | Stores bounded numeric/status/outcome values only and adds no HTTP route. |
| internal/runtime/{service,generate,stream}.go | P10-T01/T02 | Request observation, actual reverse duration and stream first-record/text measurement | Surrounds but does not alter the account → resolver → concrete provider path. |
| internal/geminiweb/{session_refresh,health}.go, internal/accounts/pool.go | P10-T02 | Safe refresh/rotation/profile/cooldown facts | Supplies only aggregates and reviewed profile name, never private session fields. |
| internal/api/internal/server.go, internal/app/module.go, cmd/runtime/main.go | P10-T01/T02 | Safe HTTP/lifecycle records and composition-root metrics | Retains fixed route set and does not expose a debug/metric endpoint. |
| docs/{OPERATIONS,SECURITY-MODEL}.md | P10-T03 | Operator and security runbooks | Documents only the fixed reverse runtime and rollback behavior. |

## Phase 11 ownership

| File | Task | Responsibility | Production-path relationship |
|---|---|---|---|
| `Dockerfile`, `.dockerignore`, `compose.yml`, `deploy/docker/*` | P11-T01 | Hardened container and internal Compose delivery | Starts only the existing runtime binary, consumes secrets by file, and exposes no public port or alternate engine. |
| `deploy/kubernetes/{namespace,configmap,deployment,service,pod-disruption-budget}.yaml` | P11-T01/T03 | One-shard private runtime workload | Delivers the same config/engine under non-root, read-only, resource-bounded, one-replica controls. |
| `deploy/kubernetes/{network-policy,backend-network-policy}.yaml` | P11-T02 | Default-deny, selected backend-to-runtime path, and exact reverse-host egress | Network layer confines the fixed reverse runtime; it cannot select an alternate provider or official endpoint. |
| `deploy/kubernetes/kustomization.yaml`, `deploy/kubernetes/README.md`, `docs/DEPLOYMENT.md` | P11-T02/T03 | Deployment/rendering/operator constraints | Documents Cilium prerequisite, private service, credential mount, exact egress, and account shard rules. |
| `tests/deployment/deployment_manifest_test.go` | P11-T01..03 | Static delivery invariant regression | Written only; Phase 12 executes it with the repository suite. |
