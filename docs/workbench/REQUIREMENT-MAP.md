# Requirement Map

## Current verification status (2026-07-31)

The detailed phase tables below preserve their original implementation and test
intent. Historical wording such as "written, unexecuted" is superseded by the
executed Phase 12 matrix in `docs/TEST-MATRIX.md` and
`docs/audit/TEST-VERIFICATION.md`.

| Scope | Current status | Evidence |
|---|---|---|
| P00-P04, P05-T01/P05-T03/P05-T04, P06-P10 | verified | focused suites plus `go test ./... -count=1` passed. |
| P05-T02 response ID / finish reason | blocked | CP-002/PP-001 documents the missing direct protocol evidence; no private index was invented. |
| P11 deployment artifacts | implemented_unverified | static deployment tests, Compose config, and Kustomize render passed; no image build or live cluster enforcement. |
| P12-T01 and P12-T03 | verified | exact scanner/test/build/source-audit evidence recorded. |
| P12-T02 live smoke and P12-T05 release artifact | blocked | no live authorization; Docker daemon unavailable and no release environment/digest. |

## Phase 2

| Requirement | Task | Intended implementation | Intended test |
|---|---|---|---|
| REV-002 | P02-T01 | Operator-owned credential file snapshots only | `TestParseCredential*`, `TestCredentialStore*` â€” written, unexecuted |
| REV-010 | P02-T01 | Credentials remain outside canonical inference DTO | Existing DTO regression plus opaque `geminiweb` credentials â€” unexecuted |
| ACC-001 | P02-T01 | Strict file/directory permission policy with explicit warning policy | `TestCredentialStorePermissionPolicy` â€” written, unexecuted |
| ACC-002 | P02-T01 | Snapshot/string/header redaction | `TestRedact*` â€” written, unexecuted |
| ACC-003 | P02-T01 | Atomic snapshot publication | `TestCredentialStoreReloadsAtomically*` â€” written, unexecuted |
| ACC-004 | P02-T01 | Immutable old snapshot held by callers | `TestCredentialStoreReloadsAtomically*` â€” written, unexecuted |
| SEC-005 | P02-T01 | Redact `Cookie`, `Authorization`, `X-Goog-AuthUser`, XSRF, SAPISIDHASH | `TestRedactHeaders*`, `TestRedactStringMap*` â€” written, unexecuted |
| ACC-009 | P02-T02 | Account state, request counts, concurrency control | health/limiter tests â€” written, unexecuted |
| ACC-010 | P02-T03 | Conversation-account stickiness | pool sticky test â€” written, unexecuted |
| ACC-011 | P02-T02/P02-T03 | Exponential cooldown and selection exclusion | cooldown/selector tests â€” written, unexecuted |
| ACC-012 | P02-T02/P02-T03 | Healthy-only new-request eligibility | pool/selector tests â€” written, unexecuted |

## Phase 3

| Requirement | Task | Implementation | Intended test |
|---|---|---|---|
| REV-001, REV-005, REV-008 | P03-T01 | Fixed-host direct Gemini Web HTTPS transport with account-owned proxy and no redirect propagation | `transport_test.go` â€” written, unexecuted |
| SYS-001, SYS-003 | P03-T01 | Context/timeout-bound reverse calls with secret-free typed errors | `transport_test.go` â€” written, unexecuted |
| ACC-005..009 | P03-T02/P03-T03 | Dynamic bootstrap data, immutable session snapshots, refresh/rotation, and account health transitions | `bootstrap_test.go`, `parser_test.go`, `session_test.go` â€” written, unexecuted |
| SYS-006 | P03-T04 | One protocol-profile owner for private RPC, query, form, and array positions | `profile_test.go` plus profile-backed fixtures â€” written, unexecuted |
| SYS-007 | P03-T04 | Explicit profile fixture version and documented regression requirement | `profile_test.go` plus Phase 12 fixture matrix â€” written, unexecuted |
| SYS-008 | P03-T04 | Fixed profile validates declared facts and never infers or repairs unknown protocol fields | `profile_test.go` â€” written, unexecuted |

## Subsequent phase ownership

## Phase 4

| Requirement | Task | Implementation | Intended test |
|---|---|---|---|
| MOD-001 | P04-T02 | Exact lookup refreshes one time, then returns `model_not_available` | exact-miss resolver regression â€” written, unexecuted |
| MOD-002 | P04-T02 | Exact match never resolves to a different discovered model | exact/no-fallback regression â€” written, unexecuted |
| MOD-003 | P04-T02 | Only canonical policy aliases choose eligible discovered models | policy resolver regression â€” written, unexecuted |
| MOD-004 | P04-T02/P05-T03 | Resolver returns requested/resolved account-scoped metadata for canonical response wiring | resolver regression written; provider wiring deferred to P05 |
| MOD-005 | P04-T01/P04-T02 | Dedupe/sort/scoring is independent of bootstrap HTML order | registry and permutation regression â€” written, unexecuted |
| MOD-003..005 | P04-T03 | Reverse-only cached/rate-limited capability verification augments but never invents bootstrap facts | capability-probe regression â€” written, unexecuted |

## Phase 5

| Requirement | Task | Implementation | Intended test |
|---|---|---|---|
| SYS-001, SYS-006 | P05-T01/P05-T02 | Profile-v1-owned request fields and strict reverse record parsing with context-bound transport in the concrete provider | request-builder and response-decoder regressions â€” written, unexecuted |
| CON-* | P05-T01/P05-T03 | Validated account/model/profile-sticky continuation state is encoded and returned only from decoded upstream facts | conversation and runtime continuation regressions â€” written, unexecuted |
| REV-001, REV-003 | P05-T03 | One account-bound `GeminiWebReverseProvider`, exact model/account binding, no provider/model fallback | provider/runtime path regressions â€” written, unexecuted |
| MOD-001..005 | P05-T03 | Account selector and dynamic resolver are in the production inference path before the direct reverse call | runtime resolution regression â€” written, unexecuted |
| API-001..005 | P05-T04 | Exact canonical non-stream route decodes the existing DTO and emits its fixed-engine response/error shape | internal route regression â€” written, unexecuted |

## Phase 6

| Requirement | Task | Intended implementation | Intended test |
|---|---|---|---|
| STR-001, STR-002 | P06-T01/P06-T02 | Incremental body read, bounded byte framing, reviewed record decode, cumulative-state delta emission, and upstream first-record timing | split chunk, incremental provider, and canonical-event regressions â€” written, unexecuted |
| STR-003, STR-006, STR-007 | P06-T04 | SSE flush, request-scoped cancellation, configured idle timeout, and optional non-model heartbeat | disconnect/timeout/heartbeat regressions â€” written, unexecuted |
| STR-004, STR-005 | P06-T03 | Persist emitted text/thought prefixes through same-account retry and fail on mismatch | matching-prefix and mismatch regressions â€” written, unexecuted |
| SYS-006..008 | P06-T01 | Stream parser uses profile-owned record facts and fails closed on an unreviewed private shape | malformed stream fixture regression â€” written, unexecuted |
| API-001..005 | P06-T02/P06-T04 | Existing canonical event sequence is emitted through the existing stream route without contract changes | event lifecycle and SSE route regression â€” written, unexecuted |

## Phase 7

| Requirement | Task | Intended implementation | Intended test |
|---|---|---|---|
| MED-001 | P07-T01 | Sniffed/normalized MIME allowlist for canonical inline data; filename is never trusted as MIME evidence | allowed MIME, mismatch, and unsupported MIME regressions â€” written, unexecuted |
| MED-002 | P07-T01 | Fixed max-file, per-file, and aggregate-byte limits before a reverse upload request | count/per-file/aggregate limit regressions â€” written, unexecuted |
| MED-003 | P07-T01 | Base64 is fully decoded or rejected; no slice/truncate success behavior | boundary and malformed-base64 regressions â€” written, unexecuted |
| MED-004 | P07-T01 | Derived safe upload name and sniffed MIME; no user filename controls the decision | filename-independent MIME regression â€” written, unexecuted |
| MED-005 | P07-T01 | Account-bound fixed content-push upload has request context/timeout and no arbitrary URL | cancellation/timeout/fixed-host regressions â€” written, unexecuted |
| MED-006 | P07-T02 | Every redirect URL is validated before authenticated media fetch; untrusted targets receive no credential headers | untrusted redirect and header-leak regressions â€” written, unexecuted |
| MED-007 | P07-T02 | Exact trusted host allowlist rejects suffix/lookalike domains | lookalike-host regressions â€” written, unexecuted |
| MED-008 | P07-T02 | Fetched base64 media has source, actual size, MIME, and stream event metadata | generated-media non-stream/stream round-trip regressions â€” written, unexecuted |

## Phase 8

CP-001 is `APPROVED_WITH_CONSTRAINTS`: the only contract addition is optional
`GenerateRequest.tools[]` with `name`, optional `description`, and required
`input_schema`. The following paragraph and rows preserve the pre-Phase-12
implementation intent. Phase 12 executed the corresponding tests; current
status is the verification table at the top of this file and the task ledger.

| Requirement | Task | Implementation | Intended test evidence |
|---|---|---|---|
| TOOL-001 | P08-T01/T02 | `ToolRequestPlan` creates a request-local random nonce; prompt and `tool_call.detected` metadata use `emulated`. | prompt and runtime stream mapping regressions - written, unexecuted |
| TOOL-002 | P08-T02 | Config defaults disabled; nonempty declarations require both config enablement and `allow_emulated_tool=true`; empty opt-in remains text only. | DTO/config/preflight regressions - written, unexecuted |
| TOOL-003 | P08-T01/T02 | Strict parser returns typed failure for malformed model output and never repairs arguments, fabricates calls, or executes a tool. | malformed envelope/arguments and runtime failure regressions - written, unexecuted |
| TOOL-004 | P08-T01 | Parser recognizes only the exact nonce-bound `<GWR_TOOL_CALLS>` envelope, buffers only candidate/envelope bytes, and leaves raw JSON/markdown as text. | split-chunk, nonce, raw-JSON, and multi-envelope regressions - written, unexecuted |
| TOOL-005 | P08-T01 | Per-request allowlist and bounded strict JSON Schema validator check names, required fields, types, arrays, enums, and `additionalProperties=false`. | declaration/schema/limit regressions - written, unexecuted |
| TOOL-006 | P08-T02 | Runtime converts valid calls to existing canonical response parts/events only; no executor, registry, database, filesystem, or network tool path exists. | static wiring and generate/stream mapping regressions - written, unexecuted |

## Phase 9

| Requirement | Task | Implementation | Intended test evidence |
|---|---|---|---|
| API-006 | P09-T01/T02/T03 | Listener is bound around the canonical handler; recognized inference/admin paths require role-specific bearer credentials except explicit development plus literal-loopback bypass. | server/auth/module integration regressions - written, unexecuted |
| API-007 | P09-T01 | Standard-library server installs no CORS middleware or origin headers. | request-ID/no-CORS server regression - written, unexecuted |
| API-008 | P09-T02 | Inference and admin tokens are separately loaded/digested and identical token material is rejected. | role-separation/shared-token regressions - written, unexecuted |
| SEC-001..004 | P09-T02 | Service-token-only internal authentication, constant-time checks, and known credential query keys rejected before route access. | token parsing/redaction/query/header regressions - written, unexecuted |
| SEC-005 | P09-T03 | Models, account summaries, maintenance errors, and route responses omit private reverse/session credential data. | operational redaction/admin-route regressions - written, unexecuted |
| OBS-003, health | P09-T04 | Live/ready/providers always report fixed engine; readiness is profile-valid plus ready account. | health status/engine/account-summary regressions - written, unexecuted |


## Phase 10

| Requirement | Task | Implementation | Intended test evidence |
|---|---|---|---|
| OBS-001 | P10-T01/T02 | Typed logger and metrics accept fixed safe shapes/labels only; identifiers/error codes are normalized and no secret/prompt/body fields exist. | logger/redaction/metrics output regressions - written, unexecuted |
| OBS-002 | P10-T01 | Runtime records request ID, fixed engine, safe account/model/profile values, stream, outcome, latency, and attempt count; HTTP records use fixed route labels. | runtime/API logger field regressions - written, unexecuted |
| OBS-003 | P10-T01/T02 | Lifecycle, HTTP, and runtime records always use engine=gemini_web_reverse; fixed metrics represent the same one engine without a provider label. | logger/runtime/module regressions - written, unexecuted |
| SEC-005 | P10-T01/T03 | Expanded header/field redaction and typed records prohibit cookie, authorization, XSRF, SAPISID, and service-token values. | redaction and no-raw-startup-log regressions - written, unexecuted |
| SEC-006 | P10-T01/T03 | Payload logging is rejected by config in every environment; logger has no body/prompt/raw input. | config/logger safety regressions - written, unexecuted |
| SEC-007 | P10-T01/T03 | Production disables runtime traceback diagnostics; no debug or metrics route is added. | runtime-safety/config/route-inventory regressions - written, unexecuted |
| SEC-008 | P10-T01/T02/T03 | Metrics and logging use scalar safe facts only; tracing fails closed and no credential snapshot type crosses their boundary. | static type/output regressions - written, unexecuted |

## Phase 11

| Requirement | Task | Implementation | Intended test evidence |
|---|---|---|---|
| Production DoD | P11-T01 | Multi-stage non-root runtime, narrow build context, file secrets, read-only/tmpfs/capability/resource controls, healthcheck, and private Compose service. | deployment regression and Compose configuration passed; image build/scan remains external |
| REV-008 | P11-T02 | Runtime default-deny plus Cilium exact FQDN/TCP 443 policy for direct-code reverse/account/upload/media hosts; no official host/wildcard path. | manifest static policy regression and Kustomize render passed; live enforcement requires Cilium environment |
| SEC-009 | P11-T02 | Selected backend runtime-client pods may reach only DNS and the private runtime Service. | manifest static policy regression passed; cluster application remains external |
| SEC-010 | P11-T01/T02 | Runtime is private/ClusterIP only, with no Compose host port or public ingress/load balancer. | Docker/Compose/Service static regression and local render passed |
| ADR-004 | P11-T03 | One `Recreate` replica/static primary account shard and PDB; scale only with mutually exclusive shards or a reviewed lease. | deployment strategy static regression passed |

## Phase 12 execution evidence

| Requirement | Task | Actual evidence | Remaining limit |
|---|---|---|---|
| TST-* | P12-T01 | `gofmt -l`, `go vet ./...`, and `go test ./...` passed; equivalent reverse-only forbidden scans, Compose config, and Kustomize render passed. | CI Bash process itself was unavailable because `/bin/bash` is absent; no image build was run. |
| SRC-* | P12-T03 | Reference license/project manifests and named direct source paths audited; MIT `NOTICE` added. | No release artifact was produced. |
| REV-001..012 | P12-T04 | Reverse-only/contract/deployment suites and static audit passed. | Live Cilium enforcement and operator-owned reverse smoke are intentionally not substituted. |

| Requirement group | Planned task(s) |
|---|---|
| REV-001, REV-005, SYS-001, SYS-003, REV-008 | P03-T01, P05-T03, P11-T02, P12-T04 |
| ACC-005..009 | P03-T02, P03-T03 |
| SYS-006..008 | P03-T04, P05-T01, P05-T02, P06-T01 |
| MOD-001..005 | P04-T01..03 |
| CON-* | P05-T01, P05-T03 |
| STR-001..007 | P06-T01..04 |
| MED-001..008 | P07-T01..02 |
| TOOL-001..006 | P08-T01..02 |
| API-006..008, SEC-001..004 | P09-T01..04 |
| OBS-001..003, SEC-005..008 | P10-T01..03 |
| SEC-009..010, ADR-004 | P11-T01..03 |
| TST-*, REV-001..012 final evidence | P12-T01..05 |

No contract change beyond approved CP-001 is planned or authorized.
