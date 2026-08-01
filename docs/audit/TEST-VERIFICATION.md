# Test Verification

The retained 2026-07-31 records below are historical. The recovery checkout
was reverified on 2026-08-01 with only sanitized fixtures and local test
transport seams; no live credential-backed upstream request was made.

| Group | Command | Result | Verified scope |
|---|---|---|---|
| Forbidden dependencies | `./scripts/check-forbidden-deps.sh` via installed Git Bash at `C:\\Program Files\\Git\\bin\\bash.exe` | PASS | no prohibited dependencies/imports. |
| Forbidden hosts | `./scripts/check-forbidden-hosts.sh` via installed Git Bash at `C:\\Program Files\\Git\\bin\\bash.exe` | PASS | no forbidden production host path. |
| Formatting | `gofmt -w` then `gofmt -l` over owned Go files | PASS | formatter reported no remaining files. |
| Git whitespace check | `git diff --check` | PASS | Root repository initialized at commit `8c4fe92c0b2eae16be9cf79fcda7f49841d0bc7d`; working tree has no whitespace errors. |
| Static analysis | `go vet ./...` | PASS | complete Go module. |
| Internal | `go test ./internal/... -count=1` | PASS | canonical boundary, provider, protocol, runtime, streaming, auth, media, tool, config, observability. |
| Contract | `go test ./tests/contract/... -count=1` | PASS | schema and deployment contract assertions. |
| Integration | `go test ./tests/integration/... -count=1` | PASS | composition route -> runtime -> selector/resolver -> concrete provider -> sanitized upstream transport; streaming/cancel/upload/tool/history/readiness/reload. |
| Security | `go test ./tests/security/... -count=1` | PASS | separate service/admin tokens, redaction, request/body/upload/media/tool/CORS defenses, no tool execution. |
| Reverse-only | `go test ./tests/reverse_only/... -count=1` | PASS | one reverse engine and forbidden-path guards. |
| Full suite | `go test ./... -count=1` | PASS | all packages including new suites. |
| Binary compile | `go build ./...` | PASS | production binary/packages compile. |
| Compose | `docker compose -f compose.yml config` | PASS | local configuration/path interpolation only; no image/container. |
| Kubernetes render | `kubectl kustomize deploy/kubernetes` | PASS | local Kustomize render only; no cluster apply. |

`docker build -t gemini-web-runtime:release-verification .` was not run:
Docker is installed but its daemon is unavailable. No test was skipped to make
a command pass. `LIVE_SMOKE_GATE: NOT_AUTHORIZED` because
`ALLOW_LIVE_SMOKE` is not `true`.

## F-003 continuation verification

The owner-approved `APPROVED_WITH_CONSTRAINTS` contract was applied after the
historical rows above. The current working-tree commands all exited `0`:

| Group | Command | Result | F-003 evidence |
|---|---|---|---|
| Formatting | `gofmt -w (rg --files -g '*.go')` | PASS | PowerShell equivalent of the requested recursive format operation. |
| Whitespace | `git diff --check` | PASS | no whitespace errors. |
| Static analysis | `go vet ./...` | PASS | full module. |
| Internal | `go test ./internal/... -count=1` | PASS | optional DTO, decoder/state, mapper, stream, and regression coverage. |
| Contract | `go test ./tests/contract/... -count=1` | PASS | optional string fields, absent values, and schema requiredness. |
| Integration | `go test ./tests/integration/... -count=1` | PASS | route/runtime/reverse path and true streaming remain intact. |
| Security | `go test ./tests/security/... -count=1` | PASS | reverse-only and secret-boundary regressions remain intact. |
| Reverse-only | `go test ./tests/reverse_only/... -count=1` | PASS | sole `gemini_web_reverse` engine remains enforced. |
| Full suite | `go test ./... -count=1` | PASS | all packages. |
| Binary compile | `go build ./...` | PASS | `cmd/runtime` and all packages; Go `1.26.5`, `windows/amd64`. |

Historical assertion locations are retained above. Recovery tests are in
`internal/runtime/service_test.go` and `internal/runtime/cancel_test.go`; no
test was removed, weakened, or skipped.

## 2026-08-01 recovery continuation

The current working tree reran the complete Phase 12 local matrix after
restoring the ignored production paths. Forbidden dependency/host scans,
owned-file `gofmt`, `go vet ./...`, all focused suites, `go test ./...`,
`go build ./cmd/runtime`, `go build ./...`, Compose config with non-secret
operator path placeholders, Kustomize rendering, and `git diff --check` all
passed. No commit, image build, deployment, or credential-backed live smoke was performed.
