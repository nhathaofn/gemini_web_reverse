# Required Corrections and Disposition

This is the retained finding history from the initial audit. Status reflects
the corrective work and actual 2026-07-31 verification; no finding has been
removed from the record.

| Finding | Root cause | Files changed | Test command / evidence | Result | Final status |
|---|---|---|---|---|---|
| F-001 | Exact metadata denylist missed normalized credential-like variants. | `internal/domain/request.go`, request tests. | `go test ./internal/... -count=1`; full suite. | PASS | RESOLVED |
| F-002 | Selector-visible options could fail only in the reverse builder. | runtime generate/stream preflight, request builder, option matrix, runtime tests. | internal/integration/full suites. | PASS | RESOLVED |
| F-003 | No safe source proves response-ID or terminal finish-reason response positions. | CP-002/PP-001 only; no product field/index invented. | fixtures/direct-source review; decoder/state/full suites. | Proven fields PASS; missing evidence remains. | BLOCKED_PENDING_DECISION |
| F-004 | File-reference name was trusted beyond safe presentation. | `internal/domain/content.go`, request tests. | internal/full suites. | PASS | RESOLVED |
| F-005 | Several configuration keys had no production effect. | config, session, resolver, runtime, app, observability; configuration inventory. | config/app/runtime/integration/full suites. | PASS | RESOLVED |
| F-006 | Base Kubernetes manifest held an undeployable fake image reference. | deployment, Kustomize image target, Kubernetes README, deployment docs/tests. | deployment suite; `kubectl kustomize deploy/kubernetes`. | PASS | RESOLVED (injection mechanism) |
| F-007 | Integration/security directories and substantive tests did not exist. | `tests/integration`, `tests/security`, test support. | requested integration/security commands; full suite. | PASS | RESOLVED |
| F-008 | Implementation, workbench, and test status records conflicted. | status, ledger, map, phase, handoff, source inheritance, audit records. | manual cross-check against command record. | PASS | RESOLVED |
| F-009 | Cancellation request context was registered after `response.started`. | `internal/runtime/stream.go`, cancellation test. | internal runtime/full suites. | PASS | RESOLVED |
| F-010 | Artifact/deployment check was only static. | release verification record; no false artifact claim. | `go build`, Compose config, Kustomize render. | PASS locally; Docker/cluster checks unavailable. | RESOLVED (local scope) |

External release evidence is not silently treated as a finding resolution:
Docker daemon availability, image scan, immutable registry digest, deployed
Cilium policy, and authorized live smoke remain explicit gates in
`RELEASE-VERIFICATION.md`.
