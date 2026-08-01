# Gemini Web Runtime Workbench

This directory is the implementation trace for `GWR-ARCH-001` and
`GWR-PLAN-001`. It is intentionally separate from the product documentation
so task state, source inheritance, and verification evidence remain auditable.

The phase entry checks retain historical pre-Phase-12 planning language where
needed. Current status and executed evidence are authoritative in
`CURRENT-PHASE.md`, `TASK-LEDGER.md`, `TEST-VERIFICATION.md`, and the audit
release record.

| File | Purpose |
|---|---|
| `CURRENT-PHASE.md` | Current sequential implementation position and gate |
| `TASK-LEDGER.md` | Per-task execution and verification state |
| `REQUIREMENT-MAP.md` | Requirement-to-task/test traceability |
| `SOURCE-MAP.md` | Direct code source inheritance by behavior |
| `FILE-MAP.md` | Ownership and production-path wiring map |
| `MODEL-AND-PROTOCOL-NOTES.md` | Dynamic-model and private-protocol notes |
| `DECISIONS.md` | Implementation decisions constrained by architecture |
| `BLOCKERS.md` | Conditions requiring a stop or operator action |
| `DEFERRED-TESTS.md` | Tests written but deliberately not run before Phase 12 |
| `SESSION-HANDOFF.md` | Resume-safe current state |
| `CONTEXT-CHECK.md` | Mandatory pre-Phase-2 audit |
| `PHASE-8-ENTRY-CHECK.md` | Mandatory pre-Phase-8 audit and Phase 8 gate |
| `PHASE-9-ENTRY-CHECK.md`, `PHASE-9-T02-ENTRY-CHECK.md`, `PHASE-9-T03-ENTRY-CHECK.md`, `PHASE-9-T04-ENTRY-CHECK.md` | Per-task requirements, source inheritance, files, and deferred-test evidence for Phase 9 |
| `PHASE-9-IMPLEMENTATION-GATE.md` | Phase 9 code-reading integration gate |
| `PHASE-10-T01-ENTRY-CHECK.md`, `PHASE-10-T02-ENTRY-CHECK.md`, `PHASE-10-T03-ENTRY-CHECK.md` | Per-task requirements, source inheritance, files, and deferred-test evidence for Phase 10 |
| `PHASE-10-IMPLEMENTATION-GATE.md` | Phase 10 code-reading observability/operations gate |
| `PHASE-11-T01-ENTRY-CHECK.md`, `PHASE-11-T02-ENTRY-CHECK.md`, `PHASE-11-T03-ENTRY-CHECK.md` | Per-task requirements, source inheritance, files, and deferred-test evidence for Phase 11 |
| `PHASE-11-IMPLEMENTATION-GATE.md` | Phase 11 code-reading deployment and egress gate |
| `PHASE-12-T01-ENTRY-CHECK.md` through `PHASE-12-T05-ENTRY-CHECK.md` | Phase 12 verification, live-smoke, source-audit, reverse-only-audit, and release task entry evidence |
| `PHASE-12-SOURCE-INHERITANCE-AUDIT.md` | Direct-code/license/attribution audit for both reference repositories |
| `PHASE-12-REVERSE-ONLY-AUDIT.md` | Final static reverse-only checklist and explicit external-evidence limitations |
| `CONTRACT-CHANGE-PROPOSALS.md` | Proposals only; no unilateral contract changes |
| `RECOVERY-IMPLEMENTATION-AND-BACKEND-INTEGRATION-PLAN.md` | Sequential checkout recovery, Phase 2-12 completion, backend integration, stability, and release gates |
| `RECOVERY-G01-ENTRY-CHECK.md` | Source-control recovery and reference reproducibility evidence |
| `PHASE-5-6-9-RUNTIME-RECOVERY-ENTRY-CHECK.md` | Recovered runtime orchestration and command entry evidence |
| `RECOVERY-INTEGRATION-AUDIT.md` | Code-reading audit of route-to-runtime-to-reverse-provider wiring |
| `TEMP-CLIENT-ENTRY-CHECK.md` | Temporary canonical-runtime client scope and verification evidence |
| `TEMPORARY-CREDENTIAL-HANDOFF-ENTRY-CHECK.md` | Approved transient cookie handoff scope, ownership, and verification plan |
