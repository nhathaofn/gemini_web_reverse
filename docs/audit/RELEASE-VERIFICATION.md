# Release Verification Record

Date: 2026-07-31

## Local gates

| Gate | Result | Evidence / limitation |
|---|---|---|
| `go build ./...` | PASS | all Go packages and production command compile. |
| `docker compose -f compose.yml config` | PASS | schema/path interpolation only; no container started. |
| `kubectl kustomize deploy/kubernetes` | PASS | render only; no cluster apply. |
| Kubernetes image reference | PASS (mechanism) | base uses logical `gemini-web-runtime`; release must inject an approved `@sha256:` digest with Kustomize. |
| Docker image build/scan | BLOCKED | Docker daemon unavailable; no image, SBOM, scan, or digest was produced. |
| Live smoke | NOT_AUTHORIZED | `ALLOW_LIVE_SMOKE` is not `true`; no operator credential mount or target was used. |
| Git whitespace check | BLOCKED (not a Git worktree) | `git diff --check` was attempted; Git exited 1 with “Not a git repository”. |

## Release boundary

No image was pushed and no deployment was applied. A future release operator
must build from the repository Dockerfile, inspect and scan the image, record
an immutable digest/SBOM/rollback artifact, inject that digest through the
Kustomize image target, and verify the rendered/applied network policy before
claiming a release pass. These external gates do not authorize use of an
official Gemini endpoint or any alternate inference path.
