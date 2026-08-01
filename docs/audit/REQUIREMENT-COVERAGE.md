# Requirement Coverage

This current matrix replaces the earlier pre-correction coverage snapshot.
Detailed source inheritance and test commands remain in the companion audit
records; statuses are based on executed 2026-07-31 evidence.

| Scope | Current implementation and evidence | Status |
|---|---|---|
| P00-P04 | Fixed engine/config/guardrails, canonical DTOs, credentials, account/session/transport/profile/model routing. Scanner, internal, contract, and full suites passed. | VERIFIED |
| P05-T01 | Canonical option matrix is consistent: reverse-unsupported options fail typed before selection; exact model is never rewritten. | VERIFIED |
| P05-T02 | Decoder exposes only reviewed private response facts. Response ID and finish reason await evidence/approval in CP-002/PP-001. | BLOCKED_PENDING_DECISION |
| P05-T03/T04 | Single concrete provider and canonical generate route are wired and covered by integration/full suites. | VERIFIED |
| P06 | True upstream byte streaming, delta/state, cancellation, heartbeats, and SSE flush are covered; terminal fields remain limited only by F-003. | VERIFIED except F-003 semantics |
| P07 | Upload binding, MIME/size limits, generated-media trust boundary, redirect and SSRF controls. | VERIFIED |
| P08 | CP-001 strict tool declarations, nonce/schema/parser/history mapping, opt-in, no runtime execution. | VERIFIED |
| P09-P10 | Listener/auth/health/operations/logging/metrics/redaction. | VERIFIED |
| P11 | Hardened Docker/Compose/Kubernetes policy assets render and static-test successfully; no image build/scan or applied Cilium evidence. | IMPLEMENTED_UNVERIFIED |
| P12-T01 | All requested local scanner/test/build/render commands passed; `git diff --check` was attempted and blocked only because the workspace is not a Git worktree. | VERIFIED |
| P12-T02 | Live smoke requires explicit authorization and operator credentials. | BLOCKED |
| P12-T03 | Direct-code inheritance/license/NOTICE audit. | VERIFIED |
| P12-T04 | Static reverse-only audit. | IMPLEMENTED_UNVERIFIED |
| P12-T05 | Image release, digest, SBOM, rollback and deployment evidence. | BLOCKED |

The external P11/P12 limits do not weaken REV invariants; they only prohibit
claiming a production release without image and deployed-policy evidence.
