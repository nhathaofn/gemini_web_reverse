# Blockers

## Active F-003 protocol/contract evidence gate

`F-003: BLOCKED_PENDING_DECISION`. The locked canonical contract exposes
response-ID and terminal finish-reason semantics, but reviewed sanitized
fixtures and direct source do not establish their Gemini Web private response
positions. CP-002/PP-001 records the required owner choice: supply safe direct
evidence so named profile fields and tests can be added, or approve an explicit
canonical clarification. No guessed array index, synthetic identifier, or
synthetic `stop` reason is permitted.

This is the sole unresolved repository audit finding. It does not authorize a
contract change and does not block independent test/build/documentation work.

## Resolved Phase 8 contract and implementation gates

The prior Phase 8 declaration-surface blocker was resolved on 2026-07-31 by
the owner's `APPROVED_WITH_CONSTRAINTS` approval of CP-001. Only optional
`GenerateRequest.tools[]` is approved. Any need for `tool_choice`, a new
canonical error code, or another contract field is a new blocker requiring a
new proposal.

The Phase 8 implementation gate passed by code reading on 2026-07-31:
`GenerateRequest.tools[]` is validated into a request-local nonce plan,
encoded only into the concrete Gemini Web reverse prompt, parsed only from
true upstream text deltas, and converted to existing canonical tool output or
events. The Phase 8 tests subsequently passed in the Phase 12 repository suite.

## Resolved Phase 9 implementation gate

`PHASE_9_IMPLEMENTATION_GATE: PASS` by code reading on 2026-07-31. The
listener is composed around the fixed canonical handler, role-specific service
authentication is digest-only and constant-time, operational routes expose
only redacted facts, and readiness derives from the active profile plus
account state. P09 tests subsequently passed in the Phase 12 repository suite.


## Resolved Phase 10 implementation gate

PHASE_10_IMPLEMENTATION_GATE: PASS by code reading on 2026-07-31. Fixed safe
structured logs and metrics are wired around the existing concrete reverse path;
production traceback diagnostics are suppressed; no payload, trace exporter,
debug route, metric route, provider, or fallback was added. P10 tests
subsequently passed in the Phase 12 repository suite.

## Resolved Phase 11 implementation gate

`PHASE_11_IMPLEMENTATION_GATE: PASS` by code reading on 2026-07-31. Delivery
artifacts are non-root and internal-only, mount secrets by file, use
read-only/tmpfs controls, and give the concrete reverse runtime a default-deny
and exact FQDN egress shape. One replica/static account shard is enforced in
the supplied manifests. Deployment tests passed in the Phase 12 repository
suite.

## Other constraints

- The workspace is not a Git repository, so prior commit/build/test history
  cannot be independently established.
- Tests and builds remain deferred through Phase 11. Phase 12 is the first
  authorized verification phase.
- Phase 12 local verification passed: formatting, vet, full Go tests, both
  Git-Bash forbidden scans, Compose configuration, and Kustomize rendering.
  `git diff --check` was attempted but Git reported that this workspace is not
  a repository.
- Live smoke testing remains blocked unless the operator mounts an authorized
  credential through the intended secret path.
- Release candidate creation remains blocked without an explicitly authorized
  release environment, immutable image destination, and signing/SBOM policy;
  the Docker daemon was also unavailable for the conditional local image build.
- No alternate inference mechanism, official API, or browser automation is
  authorized as a workaround for any failure.
