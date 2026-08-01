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
| Git whitespace check | PASS | `git diff --check` passed at root commit `8c4fe92c0b2eae16be9cf79fcda7f49841d0bc7d`; documentation updates remain uncommitted. |

## Release boundary

No image was pushed and no deployment was applied. A future release operator
must build from the repository Dockerfile, inspect and scan the image, record
an immutable digest/SBOM/rollback artifact, inject that digest through the
Kustomize image target, and verify the rendered/applied network policy before
claiming a release pass. These external gates do not authorize use of an
official Gemini endpoint or any alternate inference path.

## Current F-003 continuation

The owner-approved optional/omit-only F-003 contract was applied and verified
with `go test ./... -count=1` and `go build ./...`, both exit code `0`.
`docker version` exited `1` because the Docker Desktop Linux daemon pipe is
unavailable, so `IMAGE_BUILD_GATE: BLOCKED` with
`REASON: DOCKER_DAEMON_UNAVAILABLE`; no image, SBOM, scan, or digest exists.

Current render evidence:

- `docker compose config` initially exited `1` because the required
  operator-managed secret path was absent; with non-secret placeholder paths it
  exited `0` and read no secret file.
- `kubectl kustomize deploy/kubernetes` exited `0` and rendered the static
  controls, but the image remained logical (`gemini-web-runtime`) because no
  approved digest was available.

No staging apply occurred because `ALLOW_STAGING_DEPLOY` is not `true` and no
current Kubernetes context exists. Runtime egress and live smoke therefore
remain unverified/unauthorized.
