# Deferred Tests

This file preserves the deliberate Phase 2-11 execution policy. The deferred
Go tests listed below were executed in Phase 12 and passed; current task state
is in `TASK-LEDGER.md` and `TEST-VERIFICATION.md`.

Per operator instruction, Phases 2 through 11 added tests without execution.
Phase 12 executed the complete Go suite successfully on 2026-07-31. The table
now records the coverage that was deferred; all listed Go regressions passed
through `go test ./...` unless an external platform qualifier is noted.

| Area | Tests | Execution state |
|---|---|---|
| P02 credentials | full/partial cookie, malformed input, permissions, reload, snapshot retention, SAPISIDHASH, redaction | passed in `go test ./...` |
| P02 accounts | states, cooldown, semaphore, exact/auto/sticky selection | passed in `go test ./...` |
| P03 transport | host allowlist, header ownership, proxy, redirect, timeout, cancellation | passed in `go test ./...` |
| P03 bootstrap/session | sanitized bootstrap parsing, atomic lifecycle, rotation guard, health transitions, close | passed in `go test ./...` |
| P03 protocol profile | constants, fixture version, fresh template/no static model | passed in `go test ./...` |
| P04 | dynamic registry/resolver/capability-probe tests | passed in `go test ./...` |
| P05 request/response/provider/runtime/API | canonical conversion, continuation rejection, malformed private records, fixed engine, exact route, and one reverse call | passed in `go test ./...` |
| P06 streaming | byte framing, cumulative deltas, same-account prefix retry, idle timeout, SSE flush/heartbeat, cancellation, and terminal-event tests | passed in `go test ./...` |
| P07 upload/media | MIME, count/size/base64, fixed content-push, cancellation, exact media host, redirect, MIME/size, and canonical media tests | passed in `go test ./...` |
| P08 | Declaration DTO/OpenAPI, opt-in, nonce/prompt, strict envelope chunking, allowlist, schema, history, non-stream mapping, true-stream event/error, limits, and secret-redaction tests | passed in `go test ./...` |
| P09 API/auth/health | server lifecycle, request ID/body limit/no-CORS, token digest/constant-time/role separation/query rejection, models/accounts/admin, redaction, and readiness | passed in `go test ./...` |
| P10 observability | logger JSON/field/identifier/prefix safety, redaction, production traceback policy, metric vocabulary/label safety, runtime non-stream/true-stream/failure aggregation, session hooks, and module toggle | passed in `go test ./...` |
| P11 deployment | task-specific Docker/Compose, manifest, network-policy, private-service, and shard strategy tests | static Go regression, Compose config, and Kustomize render passed; live policy enforcement remains external |
| Existing P00/P01 suite | baseline regression | passed in `go test ./...` |

Release build/image/SBOM work remains blocked because no release environment or
explicit artifact authority was provided and the Docker daemon is unavailable.
