# Architecture Deviations

The original finding identifiers are retained below. A status of `RESOLVED`
means the repository-level defect was corrected and tested; it does not imply
an unperformed production deployment or live inference request.

| ID | Original deviation | Current evidence | Status |
|---|---|---|---|
| F-001 | Credential-like metadata variants could bypass the request denylist. | normalized rejection and regression coverage. | RESOLVED |
| F-002 | Capability/model selection and reverse builder had inconsistent option handling. | unsupported canonical options now return typed `invalid_request` before account/model selection; supported selectors reach the concrete path unchanged. | RESOLVED |
| F-003 | Response identifier and finish reason lack fixture-backed private protocol positions. | Owner-approved CP-002/PP-001 makes both fields optional and omit-only when unverified; no index or value is invented; contract/mapper/stream/full regression passed. | RESOLVED (contract boundary) |
| F-004 | File-reference names crossed a trust boundary. | bounded presentation-only validation. | RESOLVED |
| F-005 | Configuration included no-op controls. | every loaded key is validated, documented, used, and tested in `CONFIGURATION-INVENTORY.md`. | RESOLVED |
| F-006 | Kubernetes contained a fake release image placeholder. | logical Kustomize image replacement target is rendered and documented; no fake published image remains. | RESOLVED |
| F-007 | Required integration and security suites were missing. | substantive near-production and security suites exist and pass. | RESOLVED |
| F-008 | Status reporting contradicted implementation/test evidence. | project/workbench/audit status records now distinguish verified, blocked, and external evidence. | RESOLVED |
| F-009 | Stream start was externally visible before cancellation registration. | registry-before-start behavior has a passing regression test. | RESOLVED |
| F-010 | Deployment proof was static only. | local binary build, Compose validation, and Kustomize render now run; image/cluster checks are explicitly external gates. | RESOLVED (local scope) |

No deviation from the single `GeminiWebReverseProvider` production path was
found.
