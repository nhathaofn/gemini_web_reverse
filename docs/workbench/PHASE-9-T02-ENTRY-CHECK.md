# Phase 9 P09-T02 Entry and Implementation Check

Date: 2026-07-31

Status: `verified`

## Requirements and direct inheritance

Requirements: `API-006`, `API-008`, `SEC-001` through `SEC-004`.

Direct source inheritance is intentionally minimal: only the general concept
of a backend service bearer token from the plan/reference review. Token
storage, separate roles, constant-time comparison, route classification, and
the explicit development-loopback exception are new standard-library
implementation. No reference OpenAI/public-auth adapter, query credential,
cookie, browser session, or provider selection behavior is inherited.

## Owned files and static result

- `internal/security/service_token.go`: validates mounted token material and
  retains only a SHA-256 digest; both comparison paths use constant-time
  comparison and formatting is redacted.
- `internal/api/internal/auth.go`: recognizes only existing canonical routes,
  applies inference/admin bearer scopes, rejects credential-like query keys,
  and leaves the three contract health routes public.
- `internal/config/validate.go` and `internal/app/module.go`: permit bypass
  only with `allow_unauthenticated_loopback=true`, exact `development`, and a
  literal loopback bind; otherwise load two distinct secret files before the
  listener is constructed.

`service_token_test.go`, `auth_test.go`, config regressions, and module
server-composition coverage passed in Phase 12. No raw service token, file
content, or path is included in an API error.
