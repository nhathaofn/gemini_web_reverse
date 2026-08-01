# Gemini Web Runtime Final Audit Report

Date: 2026-07-31

This report supersedes the earlier pre-correction baseline while preserving its
finding identifiers in `REQUIRED-CORRECTIONS.md` and
`ARCHITECTURE-DEVIATIONS.md`. It records actual command results; it does not
claim live, image, registry, or cluster evidence that was not available.

## Scope and fixed architecture

The audited production path remains fixed:

```text
Internal API -> runtime.Service -> account selector -> model resolver
-> GeminiWebReverseProvider -> Gemini Web reverse protocol -> canonical output
```

No official Gemini/Vertex API, alternate provider, provider factory, browser
automation, runtime tool executor, or inference fallback was found. Reference
README files were not used as technical authority.

## Finding disposition

| Finding | Root cause | Files changed / evidence | Verification | Final status |
|---|---|---|---|---|
| F-001 | Credential-like metadata variants were not normalized. | `internal/domain/request.go`, request regressions. | focused domain and full suite passed. | RESOLVED |
| F-002 | Options could influence selection but be rejected later by the builder. | `internal/runtime/generate.go`, `stream.go`, `internal/geminiweb/request_builder.go`, `OPTION-SUPPORT-MATRIX.md`. | internal, integration, and full suites passed. | RESOLVED |
| F-003 | No reviewed response-ID or finish-reason private position exists. | CP-002/PP-001, fixtures, `protocol/fields.go`, decoder/state evidence. | decoder/state/full suites pass for proven fields. | BLOCKED_PENDING_DECISION |
| F-004 | File-reference name was trusted as more than a presentation label. | `internal/domain/content.go`, regressions. | domain and full suite passed. | RESOLVED |
| F-005 | Loaded configuration keys did not all affect production behavior. | config/session/resolver/runtime/app/observability wiring; `CONFIGURATION-INVENTORY.md`. | config, app, runtime, integration, and full suites passed. | RESOLVED |
| F-006 | Kubernetes used a fake release image placeholder. | `deploy/kubernetes/deployment.yaml`, `kustomization.yaml`, release documentation. | deployment tests and `kubectl kustomize` passed. | RESOLVED (injection mechanism) |
| F-007 | Required integration and security suites were absent. | `tests/integration/`, `tests/security/`, shared sanitized fixture composition. | both requested suite commands and full suite passed. | RESOLVED |
| F-008 | Status records were inconsistent with evidence. | implementation/workbench/test/audit records reconciled. | documentation cross-check against the command record. | RESOLVED |
| F-009 | Stream cancellation registration followed visible start. | `internal/runtime/stream.go`, cancellation regression. | internal runtime and full suite passed. | RESOLVED |
| F-010 | Artifact/deployment proof was limited to static tests. | `go build`, Compose config, Kustomize render, `RELEASE-VERIFICATION.md`. | authorized local checks passed; unavailable external checks recorded. | RESOLVED (local scope) |

## F-003 evidence boundary

F-003 is the only unresolved repository audit finding. The reviewed fixtures
and direct reference parsers establish conversation and choice information but
not upstream response-ID or terminal finish-reason semantics. No private index,
synthetic ID, or inferred `stop` value was added. CP-002/PP-001 asks the owner
to either provide safe direct evidence or approve a contract clarification.

## Executed verification

The following all passed: both repository forbidden scanners through Git Bash,
formatting, `go vet ./...`, focused internal/contract/integration/security/
reverse-only test suites, `go test ./... -count=1`, `go build ./...`, Docker
Compose configuration rendering, and Kustomize rendering. `git diff --check`
was attempted and exited 1 because Git reports that this workspace is not a
repository; no whitespace result is claimed.

See `TEST-VERIFICATION.md` for exact commands and
`RELEASE-VERIFICATION.md` for deployment limits.

## Final gates

```text
F-002: RESOLVED
F-003: BLOCKED_PENDING_DECISION
F-005: RESOLVED
F-006: RESOLVED
F-007: RESOLVED
F-008: RESOLVED
F-010: RESOLVED (LOCAL_SCOPE)

STATIC_AUDIT_GATE: BLOCKED (F-003 requires a protocol/contract decision)
TEST_GATE: PASS
BUILD_GATE: PASS
DEPLOYMENT_VERIFICATION_GATE: BLOCKED (Docker daemon unavailable; no deployed cluster evidence)
LIVE_SMOKE_GATE: NOT_AUTHORIZED

PROJECT_AUDIT_GATE: BLOCKED
REASON: F-003_REQUIRES_CONTRACT_OR_PROTOCOL_DECISION
```

No release pass is asserted. `ALLOW_LIVE_SMOKE` is not `true`, and no
credential-backed request was made. Docker is installed but its daemon was
unavailable, so no image build, image inspection, container startup, scan,
registry digest, SBOM, or rollback artifact was produced.
