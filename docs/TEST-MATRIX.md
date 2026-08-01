# Test matrix

The first table is the historical Phase 2-11 test design. Any phrase saying
"written" or "unexecuted" in that historical section is superseded by the
2026-07-31 execution record below; it is retained to preserve the original
requirements rather than to report current status.

| Requirement | Test or gate | Current coverage |
|---|---|---|
| ADR-001 | go build command runtime | Phase 0 complete |
| REV-001 | config, app, domain, and contract fixed-engine tests | Phase 0–1 guardrail complete |
| REV-006 | reverse-only guard test | Phase 0 complete |
| REV-007 | dependency scanner plus reverse-only source scan | Phase 0 complete |
| REV-008 / SEC-009 | forbidden-host scanner plus reverse-only source scan | Source guard complete; deployment policy deferred |
| REV-009 / SYS-009 | one-value engine in config, response, event, error, and OpenAPI | Phase 0–1 contract complete |
| SYS-010 | forbidden-config-key tests | Phase 0 complete |
| REV-010 | strict GenerateRequest decoding and credential-field tests | Phase 1 complete |
| API-001..005 | event lifecycle validator and OpenAPI event contract tests | Contract-level coverage complete; runtime streaming is deferred |
| TST-REV-001 / TST-REV-002 | CI scripts and reverse-only tests | Phase 0 complete |
| TST-REV-003 | alternate-engine config tests | Phase 0 complete |
| TST-REV-006 | credential request rejection tests | Phase 1 complete |
| TST-REV-007 | fixed-engine event and error tests | Phase 1 complete |
| REV-002 / ACC-001..004 / SEC-005 | credential store and redaction tests | Written in Phase 2; unexecuted by required verification policy. |
| ACC-009..012 | account health, cooldown, limiter, pool, and selector tests | Written in Phase 2; unexecuted by required verification policy. |
| REV-001 / REV-005 / REV-008 / SYS-001 / SYS-003 | reverse transport/client tests | Written in Phase 3; unexecuted by required verification policy. |
| ACC-005..009 | bootstrap parser and session lifecycle tests | Written in Phase 3; unexecuted by required verification policy. |
| SYS-006..008 | protocol profile/current/template regression tests | Written in Phase 3; unexecuted by required verification policy. |
| MOD-001..005 | registry, capability, resolver, account-filter, and capability-probe tests | Written in Phase 4; unexecuted by required verification policy. |
| SYS-001 / SYS-006 / CON-* | request builder, continuation, and response-decoder tests | Written in Phase 5; unexecuted by required verification policy. |
| REV-001 / REV-003 / MOD-001..005 | concrete provider and runtime production-path tests | Written in Phase 5; unexecuted by required verification policy. |
| API-001..005 | exact canonical internal route, DTO rejection, fixed engine, one reverse call, and no compatibility route tests | Written in Phase 5; unexecuted by required verification policy. |
| STR-001..007 / SYS-006..008 | byte-framing, record decoding, cumulative prefix, incremental provider, retry, idle-timeout, SSE, heartbeat, and cancellation tests | Written in Phase 6; unexecuted by required verification policy. |
| MED-001..008 | inline MIME/size/base64/content-push/cancel and generated-media exact-host/redirect/MIME/size/canonical-output tests | Written in Phase 7; unexecuted by required verification policy. |

## Phase 12 execution record

The Phase 2-11 entries marked "written; unexecuted" above are superseded for
repository-local verification by the following actual 2026-07-31 execution.

| Verification | Result | Scope / limitation |
|---|---|---|
| `gofmt -w` then `gofmt -l` over non-reference Go files | pass | No file was reported after formatting. |
| `./scripts/check-forbidden-deps.sh` | pass | Executed through installed Git Bash, using the repository script. |
| `./scripts/check-forbidden-hosts.sh` | pass | Executed through installed Git Bash, using the repository script. |
| `git diff --check` | blocked (not a Git worktree) | Exact command was attempted; Git exited 1 with “Not a git repository”. No substitute result is claimed. |
| `go vet ./...` | pass | Entire Go module. |
| `go test ./internal/... -count=1` | pass | Internal contract, runtime, provider, stream, auth, media, tool, and observability coverage. |
| `go test ./tests/contract/... -count=1` | pass | Canonical contract and deployment contract coverage. |
| `go test ./tests/integration/... -count=1` | pass | Near-production composition with a sanitized reverse transport fixture. |
| `go test ./tests/security/... -count=1` | pass | Token separation, request/secret boundaries, media, tool, and CORS regressions. |
| `go test ./tests/reverse_only/... -count=1` | pass | Fixed reverse-engine guardrails. |
| `go test ./... -count=1` | pass | Entire Go module, including the new integration and security suites. |
| `go build ./...` | pass | Compiles the production binary and all packages; it is not an image release. |
| `kubectl kustomize deploy/kubernetes` | pass | Local manifest render only; no cluster policy was applied. |
| `docker compose -f compose.yml config` | pass | Local configuration validation only, using a safe non-secret path to resolve required secret-file variables; no image was built or container started. |

## Phase 8-11 requirement coverage

| Requirement group | Passing repository evidence |
|---|---|
| TOOL-001..006 | `internal/domain/tool_test.go`, `internal/geminiweb/tool_{emulation,prompt,parser,schema}_test.go`, conversation/request-builder/provider/runtime stream tests, and contract schema tests. |
| STR-001..007 | stream decoder/state/provider/runtime/SSE/cancellation tests, all included in `go test ./...`. |
| API-006..008, SEC-001..004 | internal server/auth/models/accounts/health tests, app lifecycle/module tests, config validation, and service-token tests. |
| OBS-001..003, SEC-005..008 | observability logger/redaction/metrics/runtime-safety tests plus runtime/API/app/config observation tests. |
| REV-008, SEC-009..010 | `tests/deployment/deployment_manifest_test.go`, reverse-only tests, forbidden-host scan equivalent, Compose configuration render, and Kubernetes manifest render. Live Cilium enforcement remains an operator task. |
| ADR-004 | deployment static test for one replica, `Recreate`, primary shard, PDB, and runbook constraint. |
| REV-001..012 final static evidence | `tests/reverse_only`, canonical contract tests, full repository suite, and `docs/workbench/PHASE-12-REVERSE-ONLY-AUDIT.md`. |

Docker is installed but its daemon is unavailable, so `docker build -t
gemini-web-runtime:release-verification .`, image inspection, container
startup, and image scanning were not run. `LIVE_SMOKE_GATE: NOT_AUTHORIZED`:
`ALLOW_LIVE_SMOKE` is not `true`, and no operator-owned credential mount or
target was used.
