# Phase 9 Entry Check

Date: 2026-07-31

## Preconditions

Phase 8 is `verified` with
`PHASE_8_IMPLEMENTATION_GATE: PASS`. Existing OpenAPI already fixes the Phase
9 internal route inventory, response schemas, and separate inference/admin
security schemes. No contract change is needed or authorized.

## P09-T01 scope

Requirements: `API-006`, `API-007`, `API-008` (lifecycle foundation).

Owned files:

- `internal/api/internal/server.go`;
- `internal/api/internal/routes.go`, `generate.go`, and `stream.go` only for
  configured body-limit delivery, without changing route/DTO behavior;
- `internal/app/lifecycle.go` and `cmd/runtime/main.go` for start/serve/
  graceful shutdown composition;
- focused server/lifecycle tests.

Direct source inheritance: only the general lifecycle/server composition idea
from Go `references/gemini-web-to-api/internal/server/server.go`. Its public
docs endpoint, OpenAI-compatible routes, permissive `*` CORS, and framework
dependencies are explicitly excluded. Server/auth implementation is otherwise
new and standard-library based.

## Constraints and test state

The server will expose only the canonical `/internal/v1/` paths, apply bounded
request bodies and configured timeouts, provide an HTTP request correlation
ID, and add no CORS headers. It will remain wrapped around the one
`runtime.Service` and cannot construct a reverse HTTP request.

Phase 12 is the authorized execution phase; no live credential request is
part of this entry check.

## P09-T01 implementation record

Status: `verified`.

Owned implementation now consists of `internal/api/internal/server.go`, the
configured canonical body-limit plumbing in `routes.go`, `generate.go`, and
`stream.go`, `internal/app/lifecycle.go`, `internal/app/module.go`, and
`cmd/runtime/main.go`. The listener adds a server-generated request ID,
bounded request body, configured HTTP timeouts, graceful shutdown, and no
CORS middleware. The composition root starts only the fixed internal handler;
it does not create another inference path.

`server_test.go`, `lifecycle_test.go`, app composition coverage, and existing
canonical route/SSE regression tests passed in the Phase 12 suite.
