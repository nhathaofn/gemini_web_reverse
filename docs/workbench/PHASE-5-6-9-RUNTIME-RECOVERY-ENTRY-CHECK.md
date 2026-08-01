# Runtime Recovery Entry Check

Date: 2026-08-01

Status: `verified`

## Requirements and owned files

Requirements: `REV-001`, `REV-003`, `REV-006`, `REV-009`, `REV-010`,
`API-001..008`, `MOD-*`, `CON-*`, `STR-001..007`, `SEC-005`, `OBS-001..003`.

Owned production files:

- `internal/runtime/service.go`, `generate.go`, `stream.go`, `cancel.go`;
- `cmd/runtime/main.go`;
- focused runtime tests added alongside the recovered implementation.

## Direct source inheritance

The runtime orchestration is reconstructed from the canonical domain types,
`internal/accounts`, `internal/models`, `internal/geminiweb`, existing API
routes, and the approved architecture/plan. The reference repositories are
used only for the general lifecycle idea and reviewed reverse request behavior;
their OpenAI/official routes, provider factories, browser code, permissive
fallbacks, and raw protocol surfaces are excluded.

## Required behavior

Validation precedes side effects; account selection is sticky/exact/auto;
model resolution is account-scoped and exact; the only inference call is the
selected account-bound `GeminiWebReverseProvider`; streaming emits only
upstream-derived updates and one terminal event; cancellation owns request
contexts; operational methods expose only redacted summaries. No provider
interface, alternate engine, credential-bearing DTO, or simulated stream is
introduced.

Phase 12 verification on 2026-08-01 passed the focused/internal/integration
matrix, forbidden scanners, vet, `go build ./cmd/runtime`, and `go build ./...`.
The recovered runtime is verified for this working tree; external live,
staging, image, and release gates remain separate and are not claimed.
