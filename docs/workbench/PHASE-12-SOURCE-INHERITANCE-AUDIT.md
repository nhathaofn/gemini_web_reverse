# Phase 12 Source-Inheritance Audit

Date: 2026-07-31

Status: verified

## Direct-code and license evidence

- `references/gemini-web-to-api/LICENSE` is MIT, copyright (c) 2025 Nguyễn
  Tuấn Thành. Its `go.mod` confirms it is an independent reference project,
  not a dependency of this module.
- `references/gemini-web2api/LICENSE` is MIT, copyright (c) 2026. Its
  `pyproject.toml` declares MIT and confirms it is an independent Python
  reference project, not a runtime dependency.
- The root `go.mod` has no reference-project dependency. The direct source map
  names the specific reference code areas used for concepts or constrained
  rewrites. Reference README files are not used as technical evidence.
- `NOTICE` carries the MIT attribution/permission notice for both references.

## Port and rewrite classification

| Area | Classification | Audit conclusion |
|---|---|---|
| Credential normalization, snapshot lifecycle, fixed transport, bootstrap, request/response framing, upload, and media | selective safety rewrites | Existing source map records the direct Go/Python code locations and the deliberate exclusions. The runtime is Go standard-library based and does not import either reference project. |
| `internal/geminiweb/sapisid.go` | direct algorithm port | The documented request-time hash algorithm is retained only for the Gemini Web reverse origin and has no secret output/logging path. |
| Model registry/resolution, canonical routes, account pool, true stream, API/auth, observability, and deployment policies | new or constrained integration | These are governed by the architecture/current canonical code; they do not copy a reference public API or provider model. |
| Tool emulation | strict rewrite | The references provide only declaration/prompt/history problem evidence. The nonce-bound envelope, bounded schema, request allowlist, error behavior, and real-stream integration are new safety controls. |

## Explicitly excluded source behavior

No README-derived protocol fact, public compatibility API, official SDK/API,
browser automation, cookie acquisition, environment credential flow, generic
provider/tool framework, argument repair, fabricated tool call, permissive raw
JSON parsing, full-response simulated streaming, or inference fallback was
ported.

The audit is complete as a source/license reading record. Its repository
regression evidence is provided by the Phase 12 reverse-only suite; it does not
claim a live Gemini Web request was made.
