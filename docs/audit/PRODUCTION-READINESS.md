# Gemini Web Runtime Production Readiness

Date: 2026-07-31

Current continuation note: the pre-approval entries in this report are
retained as history. The post-approval continuation evidence and final gates
at the end of this file are authoritative. No commit, push, image publish,
production deployment, credential-backed request, or live smoke was performed.

## Verified commit

`git rev-parse HEAD` — exit code `0` — `8c4fe92c0b2eae16be9cf79fcda7f49841d0bc7d`.
No commit, push, image publish, or production deployment was performed. The
worktree contains the pre-existing documentation changes plus this session's
F-003 decision/proposal/report updates and minimal optional-field comments/schema
descriptions. No production route, protocol index, inference behavior, or
reverse-only architecture was changed.

Read-only tool evidence:

- `go version` — exit code `0` — `go1.26.5 windows/amd64`.
- `go env GOOS GOARCH GOVERSION` — exit code `0` — `windows`, `amd64`,
  `go1.26.5`.
- `docker version` — exit code `1`; the client is present but the Docker
  daemon is unavailable (`dockerDesktopLinuxEngine` pipe missing).
- `kubectl version --client=true` — exit code `0` — client `v1.36.1`,
  Kustomize `v5.8.1`.
- `kubectl config current-context` — exit code `1`; no current context is set.
- `ALLOW_STAGING_DEPLOY` and `ALLOW_LIVE_SMOKE` — both are not `true`.

## Previous local verification

The retained Phase 12 record reports PASS for formatting, forbidden scans,
`go vet ./...`, all requested Go test groups, `go test ./... -count=1`,
`go build ./...`, Compose config, and Kustomize render at the verified commit:
`docs/audit/TEST-VERIFICATION.md:7-22` and
`docs/audit/FINAL-AUDIT-REPORT.md:47-54`. Those are historical local results;
the current continuation reran the required regression after the approved
contract decision.

The other repository findings remain closed as recorded in
`docs/audit/FINAL-AUDIT-REPORT.md:20-36`: F-001, F-002, F-004, F-005, F-006,
F-007, F-008, F-009, and the local-scope portion of F-010. No change was made
to those passing areas.

## F-003 investigation

The complete evidence matrix is in `docs/audit/F-003-PROTOCOL-DECISION.md:1-47`.
The reviewed sanitized non-stream and stream fixtures contain conversation and
choice facts but no response identifier or finish reason:
`fixtures/response/non_stream_complete.txt:3` and
`fixtures/stream/split_records.txt:2-4`. The malformed fixtures only exercise
failure handling.

The direct Go reference extracts `cid` and candidate choice information but
leaves `rid` empty at
`references/gemini-web-to-api/internal/modules/providers/gemini_service.go:950-968`.
Its `(conversation_id, response_id, choice_id)` tuple is an outbound
continuation form at
`references/gemini-web-to-api/internal/modules/providers/gemini_chat_session.go:135-144`,
not proof of the incoming response position. The Python reference's stream
logic yields cumulative text and returns at EOF at
`references/gemini-web2api/gemini_web2api/gemini.py:225-270`; its outer
compatibility layer fabricates `stop` at
`references/gemini-web2api/gemini_web2api.py:564-573` and is not upstream
finish-reason evidence.

## F-003 decision

**F-003: `RESOLVED`**

This is the owner-approved no-evidence Case B outcome. No private index,
request-ID alias, timestamp/UUID, EOF-derived `stop`, or compatibility-
generated value was added. `response_id` and `finish_reason` remain optional
and are omitted when no verified upstream value exists. The canonical terminal
condition remains the event type `response.completed`/`response.failed`, not
`finish_reason`, as specified by `api/internal-v1.openapi.yaml:950-1018` and
`internal/domain/event.go:5-33`.

CP-002 / PP-001 is `APPROVED_WITH_CONSTRAINTS` in
`docs/workbench/CONTRACT-CHANGE-PROPOSALS.md:55-185`. The proposal records the
owner-approved optional/omit-only behavior, backend impact, migration, and
tests. It is applied in `internal/domain/conversation.go:5-15`,
`internal/domain/event.go:20-38`, and
`api/internal-v1.openapi.yaml:721-725,1013-1018` without adding a private
protocol index.

## Regression tests

Required commands were run after the approved proposal was applied. Exit codes
are:

```text
gofmt -w (rg --files -g '*.go')                 0
git diff --check                                0
go vet ./...                                    0
go test ./internal/... -count=1                 0
go test ./tests/contract/... -count=1           0
go test ./tests/integration/... -count=1        0
go test ./tests/security/... -count=1           0
go test ./tests/reverse_only/... -count=1       0
go test ./... -count=1                          0
```

The first command is the PowerShell equivalent of the requested recursive
format command. No test was deleted, weakened, or skipped. New F-003 coverage
is recorded at `internal/domain/optional_fields_test.go:9-124`,
`internal/runtime/generate_test.go:50-94`,
`internal/runtime/stream_test.go:13-52`, and
`tests/contract/schema_test.go:164-190`.

Current gate: `TEST_GATE: PASS`.

## Go build

`go build ./...` — exit code `0` — compiled in this continuation; the prior
F-003 gate no longer blocks the binary-build gate. Current continuation
evidence is `windows/amd64`, Go `1.26.5`, with `cmd/runtime` and all module
packages compiled on HEAD `8c4fe92c0b2eae16be9cf79fcda7f49841d0bc7d` plus
uncommitted working-tree changes; no release binary was written with `-o`.

`GO_BUILD_GATE: PASS`

## Container image

Static Dockerfile review found the expected multi-stage build at
`Dockerfile:3-18`, a single copied binary at `Dockerfile:27`, non-root user at
`Dockerfile:30`, traceback suppression at `Dockerfile:32`, and a healthcheck at
`Dockerfile:36-37`. Compose statically specifies read-only mode, dropped
capabilities, tmpfs, file secrets, and bounded resources at
`compose.yml:8-27` and `compose.yml:57-72`.

`docker version` exited `1`: the client is present but the
`dockerDesktopLinuxEngine` daemon pipe is unavailable. The required build and
inspection commands were therefore not executed:

```text
docker build -t gemini-web-runtime:release-verification .
docker image inspect gemini-web-runtime:release-verification
docker image history --no-trunc gemini-web-runtime:release-verification
```

No image history or image filesystem can be claimed secret-free. No build
argument or credential was supplied.

`IMAGE_BUILD_GATE: BLOCKED`
`REASON: DOCKER_DAEMON_UNAVAILABLE`

## SBOM and image scan

`syft`, `trivy`, and `grype` were not installed; Docker Scout is only a client
plugin and no image exists to scan. No SBOM was produced at
`docs/audit/artifacts/sbom.spdx.json`. OS packages, Go modules, Critical/High
CVEs, secrets, misconfiguration, user, ports, and writable paths therefore
remain unverified. No vulnerability exception was requested or approved.

`IMAGE_SCAN_GATE: BLOCKED`

## Immutable digest

No image was built, pushed, or assigned a registry digest. The operator release
inputs `GWR_RELEASE_IMAGE_DIGEST`, `GWR_REGISTRY`, and
`GWR_STAGING_CONTEXT` were not configured. The checked-in Kustomize mechanism
requires a release-time immutable replacement at
`deploy/kubernetes/kustomization.yaml:10-16`; the base workload intentionally
still uses the logical name at `deploy/kubernetes/deployment.yaml:43-47`.

`IMMUTABLE_DIGEST: NOT_VERIFIED` (not a separate final-gate row; it blocks the
deployment artifact gate).

## Deployment artifact verification

Current render commands:

```text
docker compose config                       PASS (exit 0 with non-secret placeholder paths)
kubectl kustomize deploy/kubernetes         PASS (exit 0; render only)
```

The first Compose invocation failed closed with exit `1` because
`GWR_INFERENCE_TOKEN_FILE` was absent. The successful render used only
non-secret operator-managed path placeholders; no secret file was read and no
container started. These renders do not constitute a release artifact because
no approved `registry/path@sha256:...` image was available. Static manifest review confirms non-root/read-only/tmpfs,
secret mounts, probes, resources, dropped capabilities, and no public
ClusterIP exposure at `deploy/kubernetes/deployment.yaml:33-107` and
`deploy/kubernetes/service.yaml:10-18`. Selector alignment is present at
`deploy/kubernetes/deployment.yaml:14-22` and
`deploy/kubernetes/service.yaml:11-13`.

`DEPLOYMENT_ARTIFACT_GATE: BLOCKED` — final digest injection was not possible;
the render remains logical-image-only.

## Staging deployment

No apply was attempted. `ALLOW_STAGING_DEPLOY` is not `true`,
`kubectl config current-context` exited `1`, and `kubectl config view --minify`
also exited `1` because no current context exists. No staging context or
operator secret mount was supplied. No Secret content was read or printed.

`STAGING_DEPLOYMENT_GATE: NOT_AUTHORIZED`

## Network egress verification

Manifest-only evidence exists, but no pod/runtime evidence exists because there
is no authorized staging deployment:

| Destination class | Expected | Manifest result | Runtime result | Status |
|---|---|---|---|---|
| Gemini Web reverse | allow | Exact Cilium FQDN allowlist includes `gemini.google.com` and `accounts.google.com` at `deploy/kubernetes/network-policy.yaml:42-71`. | Not run; no healthy pod/context. | BLOCKED |
| Upload/media allowlist | allow | `content-push.googleapis.com`, `lh3.googleusercontent.com`, and `work.fife.usercontent.google.com` are exact allowlist entries at `deploy/kubernetes/network-policy.yaml:61-71`. | Not run; no healthy pod/context. | BLOCKED |
| Official Gemini API | deny | No allow entry; default-deny policy is at `deploy/kubernetes/network-policy.yaml:4-15`. | Not run. | BLOCKED |
| Vertex AI | deny | No allow entry; default-deny policy is at `deploy/kubernetes/network-policy.yaml:4-15`. | Not run. | BLOCKED |
| Arbitrary Internet host | deny | No wildcard/Internet egress allow; exact FQDN rules are the only runtime egress at `deploy/kubernetes/network-policy.yaml:66-75`. | Not run. | BLOCKED |

Backend runtime-only egress is statically scoped to the labeled client profile
at `deploy/kubernetes/backend-network-policy.yaml:10-24`; it was not enforced
or tested in a cluster. Redirect/cookie safety remains supported by the local
static audit at `docs/audit/SECURITY-AUDIT.md:12-14`, but no live redirect test
was authorized.

`EGRESS_VERIFICATION_GATE: BLOCKED`

## Live smoke

No live smoke request was made. `ALLOW_LIVE_SMOKE` is not `true`; no
operator-owned credential was mounted, no staging deployment was healthy, and
no prompt, response, cookie, authorization token, or session payload was
requested or recorded.

`LIVE_SMOKE_GATE: NOT_AUTHORIZED`

## Log and secret verification

The prior local security/redaction evidence remains PASS for credential
isolation, reverse transport boundaries, media redirects, and safe structured
observability at `docs/audit/SECURITY-AUDIT.md:5-21`; the logger's fixed safe
fields include request ID, engine, and reduced account ID at
`internal/observability/logger.go:194-196`. No staging or live logs existed to
inspect in this session. No secret value is included in this report.

## Remaining risks

- F-003 is resolved under owner-approved `APPROVED_WITH_CONSTRAINTS`; future
  upstream field support still requires new direct evidence and fixtures.
- No production image, SBOM, vulnerability scan, immutable digest, rollback
  image, or digest-pinned render exists.
- Staging rollout, applied NetworkPolicy/Cilium enforcement, runtime egress,
  and live smoke remain unverified or unauthorized.
- Production approval is therefore not granted.

## Final gates

```text
F-003: RESOLVED
TEST_GATE: PASS
GO_BUILD_GATE: PASS
IMAGE_BUILD_GATE: BLOCKED
IMAGE_SCAN_GATE: BLOCKED
DEPLOYMENT_ARTIFACT_GATE: BLOCKED
STAGING_DEPLOYMENT_GATE: NOT_AUTHORIZED
EGRESS_VERIFICATION_GATE: BLOCKED
LIVE_SMOKE_GATE: NOT_AUTHORIZED

PROJECT_AUDIT_GATE: PASS
PRODUCTION_APPROVAL: BLOCKED
REASON: CONTAINER_STAGING_AND_LIVE_VERIFICATION_INCOMPLETE
```

All gates must be `PASS` before production approval can change to `PASS`.

## Mandatory reverse-only declaration

```text
Inference engine: gemini_web_reverse
Official Gemini API: absent
Vertex AI: absent
Alternative providers: absent
Browser automation: absent
Inference fallback: absent
Cookie in inference requests: absent
Simulated streaming: absent
Silent exact-model fallback: absent
Runtime tool execution: absent

F-003 resolved: yes
Tests passed: yes
Go build passed: yes
Image built: no
Image scanned: no
Immutable digest verified: no
Staging deployed: no
Egress verified: no
Live smoke passed: no
PRODUCTION_APPROVAL: BLOCKED
```

## Required final declaration

```text
F-003 resolved without invented protocol data: yes
response_id optional: yes
finish_reason optional: yes
Fake response ID: absent
Default stop reason: absent
Tests passed: yes
Go build passed: yes
Image build executed: no
Staging deployed: no
Live smoke executed: no
PROJECT_AUDIT_GATE: PASS
PRODUCTION_APPROVAL: BLOCKED
```
