# Context Check — Required Before Phase 2

This is a historical pre-Phase-2 entry audit. It records the starting state and
the planned sequence; it is not the current implementation status. Use
`CURRENT-PHASE.md`, `TASK-LEDGER.md`, and `SESSION-HANDOFF.md` for the current
2026-07-31 result.

Completed before any Phase 2 production-logic edit.

## Documents and code read

- `TAI-LIEU-KIEN-TRUC-GEMINI-WEB-RUNTIME.md` (`GWR-ARCH-001`) — full read.
- `PLAN-AI-TRIEN-KHAI-GEMINI-WEB-RUNTIME.md` (`GWR-PLAN-001`) — full read.
- All current repository Go source, configuration, CI scripts, OpenAPI
  contract, tests, and status documents under `docs/` — full read.
- Reference repository file inventories — direct source paths identified.
- Direct Phase 2 reference locations in Go `gemini_service.go` and Python
  `gemini.py` were inspected; further task-specific direct reads precede each
  implementation.

README files were not used as technical sources.

## Historical Phase 0–1 state (superseded)

| Phase | Code-inspected state | Verification evidence available now |
|---|---|---|
| Phase 0 | Go module, fixed engine guard, forbidden config validation, CI scanner scripts, and reverse-only tests exist. | Existing docs label tasks done, but workspace has no `.git` directory and no test/build is re-run during Phases 2–11. |
| Phase 1 | Canonical domain request/response/event/error types, strict request decoding, OpenAPI contract, and contract tests exist. | Existing docs label tasks done; current code inspection confirms no inference route/provider/transport implementation exists. |

The current production executable is a Phase 0 skeleton. Its current path is:

```text
cmd/runtime → config load/validation → app.Module.Start → fixed-engine log
```

At that historical point there was no production inference path. In particular,
no route, runtime service, account selector, model resolver, reverse provider,
reverse transport, request builder, or response/stream decoder had yet been
implemented.

Phase 2 subsequently added credential/account composition wiring only. It does
not alter this statement about inference: no endpoint can yet generate output.

## Required phase sequence

1. Phase 2 — credential and account core
2. Phase 3 — reverse transport and bootstrap
3. Phase 4 — model registry and routing
4. Phase 5 — request builder and non-stream generation
5. Phase 6 — true streaming
6. Phase 7 — upload and generated media
7. Phase 8 — tool emulation
8. Phase 9 — internal API, authentication, and health
9. Phase 10 — observability and operations
10. Phase 11 — deployment and network enforcement
11. Phase 12 — full test, audit, and release

## REV invariants

| ID | Required invariant |
|---|---|
| REV-001 | Gemini Web private reverse protocol is the only inference mechanism. |
| REV-002 | Operator-owned Gemini Web cookie/session material is the credential source. |
| REV-003 | Retry/refresh/rotate/cooldown/reverse-account behavior only; no official fallback. |
| REV-004 | Any anonymous flow remains a Gemini Web reverse flow. |
| REV-005 | Direct HTTP only; no browser automation or DOM tooling. |
| REV-006 | One production `GeminiWebReverseProvider`; no extensible provider system. |
| REV-007 | CI blocks official SDKs and browser dependencies. |
| REV-008 | Egress only for necessary Gemini Web reverse/upload/media hosts. |
| REV-009 | Canonical API fixes engine at `gemini_web_reverse` and has no provider field. |
| REV-010 | Inference request never contains cookie/credential material. |
| REV-011 | Exact-model miss returns an error; only policy aliases resolve dynamically. |
| REV-012 | Tests/CI prove reverse-only behavior, transport path, redaction, and fixed engine. |

## Canonical API contract now

- Routes are exactly the `/internal/v1/*` routes declared in
  `api/internal-v1.openapi.yaml`, including non-stream, SSE, cancellation,
  models, accounts, health, and admin refresh/reload routes.
- `GenerateRequest` has request ID, account policy, model selector, messages,
  options, conversation state, and metadata only. Unknown fields and
  credential-like metadata are rejected.
- The engine is the sole value `gemini_web_reverse` in responses, events, and
  errors. There is no provider field.
- Event lifecycle begins with `response.started`, dynamically resolved model
  precedes text/thought output, sequences increase, and exactly one terminal
  event ends a validated stream.
- Error codes and event types are already contract-locked. No change is
  authorized during this work.

## Files intentionally absent before implementation (historical)

- Phase 2 account, credential, redaction packages and tests.
- Phase 3 `geminiweb` transport/client/bootstrap/session/protocol packages and
  sanitized fixtures.
- Phase 4 models packages.
- Phase 5 runtime service/provider/request/response path and generate route.
- Phase 6 decoder/state/SSE/cancel path.
- Phase 7 upload/media/security path.
- Phase 8 tool emulation path.
- Phase 9 internal API server/auth/health/routes.
- Phase 10 logger/metrics implementation.
- Phase 11 Docker, compose, Kubernetes, and network-policy artifacts.
- Integration and security test suites, fixtures, `NOTICE`, and release work.

## Blockers found at the initial context check

No architecture or source-document blocker exists. The workspace lacks Git
metadata, so historical Phase 0–1 verification cannot be reconstructed. Live
smoke testing will require an operator-provisioned authorized credential in
Phase 12. Neither condition authorizes a different inference mechanism.
