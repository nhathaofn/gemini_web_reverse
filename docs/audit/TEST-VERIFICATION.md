# Test Verification

All records below are current, executed 2026-07-31 results. Tests use only
sanitized fixtures and local test transport seams; none made a live
credential-backed upstream request.

| Group | Command | Result | Verified scope |
|---|---|---|---|
| Forbidden dependencies | `./scripts/check-forbidden-deps.sh` via installed Git Bash | PASS | no prohibited dependencies/imports. |
| Forbidden hosts | `./scripts/check-forbidden-hosts.sh` via installed Git Bash | PASS | no forbidden production host path. |
| Formatting | `gofmt -w` then `gofmt -l` over owned Go files | PASS | formatter reported no remaining files. |
| Git whitespace check | `git diff --check` | BLOCKED (not a Git worktree) | Exact command was attempted; Git exited 1 with “Not a git repository”. |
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
