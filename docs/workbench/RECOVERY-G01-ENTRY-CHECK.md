# Recovery G-01 Entry Check

Date: 2026-08-01

Status: `verified`

## Requirements and scope

Requirements: `ADR-001`, `REV-007`, `REV-012`, `P00-T01`, `P12-T01`.

Owned files: `.gitignore`, `.gitmodules`, and the recovery/workbench status
records. The direct evidence is the current Git index and the pinned gitlink
commits already present in `references/`.

## Findings before implementation

- The unanchored `runtime` ignore pattern matched both missing production paths
  `internal/runtime/**` and `cmd/runtime/**`.
- The two reference directories are gitlinks at commits
  `9792a984c889a153fea69c8373ab5f13138bc16a` and
  `9c3d2fec23a4249c92cd135e2763a1e51592e2b8`, but `.gitmodules` was absent.
- `go test ./... -count=1` failed during package setup because
  `internal/runtime` was missing.

## Implementation and gate

The ignore entries are repository-root anchored and `.gitmodules` restores
clone metadata for the existing pinned gitlinks. `git check-ignore --no-index`
reports no ignore match for `internal/runtime/**` or `cmd/runtime/**`; the
current Phase 12 matrix passes. G-01 is verified for this working tree. Root
binary names remain intentionally ignored.
