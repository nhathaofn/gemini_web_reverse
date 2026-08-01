# Recovery Integration Audit

Date: 2026-08-01

Status: `verified`

## Non-stream path

`internal/api/internal/routes.go` dispatches the exact canonical path to
`generate.go`, which strict-decodes the domain request and calls
`runtime.Service.Generate` once. `internal/runtime/generate.go` validates
before side effects, selects a ready account through `accounts.Pool`, acquires
and releases its limiter, resolves a reverse-discovered model, prepares the
opt-in tool plan, and calls only the account-bound concrete
`GeminiWebReverseProvider.Generate`. The provider owns upload, request
building, reverse transport, decoding, and media guards; the runtime maps only
safe decoded facts into the fixed response.

## Streaming and cancellation path

`internal/runtime/stream.go` registers the request cancellation function before
emitting `response.started`. It uses the same selector/resolver/limiter and
concrete provider, consumes upstream `StreamUpdate` values, validates canonical
event order/sequence, emits estimated usage, and emits exactly one terminal
event on success or a typed failure on a non-cancellation error.
`internal/runtime/cancel.go` cancels only an active request. The API SSE route
flushes each event and propagates delivery/context cancellation into the same
provider stream; the provider closes the upstream body and never calls the
non-stream method to simulate streaming.

## Boundary and recovery findings

- No provider interface, factory, registry, alternate engine, official API,
  browser dependency, credential-bearing DTO, or raw body/error path was added.
- Account/session/model/protocol private facts remain below the
  `internal/geminiweb` boundary; runtime receives only concrete provider
  results and safe domain records.
- `.gitignore` no longer hides `internal/runtime/**` or `cmd/runtime/**`;
  `.gitmodules` matches the two existing pinned gitlinks.
- Focused and full tests, forbidden scanners, vet, builds, Compose config, and
  Kustomize rendering passed on this working tree. Live smoke, cluster egress,
  image, SBOM, and release gates remain external and are not inferred from
  local fixtures.
