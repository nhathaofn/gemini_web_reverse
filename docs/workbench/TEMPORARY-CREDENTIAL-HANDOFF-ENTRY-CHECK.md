# Temporary Credential Handoff Entry Check

Status: `implemented_unverified`

## Approved scope

The user approved a local testing flow in which the temporary client accepts a
Gemini cookie and hands it to an explicitly enabled, admin-authenticated
runtime endpoint. The cookie is transient runtime state only; it is not added
to `domain.GenerateRequest` or any canonical response/event.

## Requirements

- `REV-001`, `REV-003`, `REV-009`: all inference remains on the existing
  account-bound `GeminiWebReverseProvider` path.
- `REV-010`: cookie input is isolated to the handoff operation and is not a
  canonical inference field or metadata value.
- `SEC-005..008`: no cookie persistence, logging, metrics, tracing, response
  echo, query credential, or untrusted redirect forwarding.
- `API-006..008`: handoff is admin-token protected and loopback-only when the
  temporary feature is enabled; inference keeps its separate bearer token.

## Source inheritance

- `internal/geminiweb/credential.go`, `cookie_store.go`: strict raw-cookie
  parsing and immutable opaque snapshots.
- `internal/geminiweb/provider.go`, `session_refresh.go`: same-account reverse
  bootstrap and session lifecycle.
- `internal/api/internal/accounts.go`, `auth.go`: admin route boundary and
  redacted action responses.
- Reference repos: cookie parsing/header construction only; their persistent
  env/file/cache behavior is intentionally not copied.

## Owned files

- Runtime/config/API/provider changes under `internal/`.
- `scripts/run-mvp.ps1` local config support.
- `tools/runtime-client/*` temporary client and usage documentation.

## Verification plan

- Parse and format all changed Go/PowerShell files.
- Unit-test temporary publish/rollback/clear and route/auth behavior.
- Run repository test suites, build, forbidden-dependency scan, and diff check.
- Do not claim credential-backed live inference until the operator supplies a
  cookie and explicitly runs the client handoff.
