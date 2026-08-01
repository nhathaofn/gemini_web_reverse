# Temporary Client Entry Check

Status: `implemented_unverified`

## Scope and requirements

- `API-001..008`: call only the fixed canonical internal HTTP routes and preserve
  the existing request, response, and SSE event contract.
- `REV-001`, `REV-005`, `REV-006`, `REV-009`: demonstrate the one
  `gemini_web_reverse` runtime path without browser automation, provider
  selection, or a client-side fallback.
- `REV-010`, `SEC-005`: keep Gemini session material inside operator-provisioned
  runtime configuration; the client sends only the separate runtime inference
  service token.

## Source inheritance

- `internal/api/internal/routes.go` and `auth.go`: exact route inventory and
  inference bearer-token boundary.
- `docs/BACKEND-INTEGRATION.md`: health → models → generate/stream → cancel
  lifecycle.
- `AGENTS.md` and `GWR-ARCH-001`: reverse-only and credential-boundary
  invariants.

## Owned files

- `tools/runtime-client/runtime-client.ps1`
- `tools/runtime-client/README.md`

The client is outside production Go packages and is not imported by runtime
composition. No existing runtime file is changed by this task.

## Implementation and verification

- `implemented_unverified`: PowerShell client implements health, models,
  accounts, non-stream generate, incremental SSE display, and cancel.
- `implemented_unverified`: no `-Cookie` input or cookie-bearing request path is
  exposed; the documented alternative is `-TokenFile` for the runtime inference
  token.
- `verified`: PowerShell parser completed without syntax errors.
- `implemented_unverified`: a live probe was attempted against `127.0.0.1:4982`,
  but that port is currently owned by an unrelated `svchost` HTTP service and
  returned `404 Cannot GET /internal/v1/health/live`; no runtime inference or
  prompt was sent.
