# Source Map

Sources are direct code references, not README claims. The implementation must
record the exact behavior inherited and any safety rewrite.

## Phase 2 sources

| New behavior | Source repository/file | Source location | Inheritance / required rewrite |
|---|---|---|---|
| Cookie normalization and isolated snapshot lifecycle | Go `gemini-web-to-api` | `internal/modules/providers/gemini_service.go` (`CookieStore`, `cleanCookie`, rotation/cache lifecycle) | Selective design reference; replace mutable shared fields/cache with immutable atomic credential snapshots and no secret logging. |
| Full cookie plus SAPISID extraction | Python `gemini-web2api` | `gemini_web2api/gemini.py` (`load_cookie`) | Port supported credential input behavior; do not retain its error logging or mutable global cache. |
| SAPISIDHASH derivation | Python `gemini-web2api` | `gemini_web2api/gemini.py` (`make_sapisidhash`) | Port only the request-time hash algorithm; value remains non-serializable/redacted. |
| mtime-triggered credential reload | Python `gemini-web2api` | `gemini_web2api/gemini.py` (`load_cookie`) | Port the change-detection idea with atomic immutable snapshot publication and permission validation. |
| `auth_user` / proxy ownership | Python `gemini-web2api` | `gemini_web2api/gemini.py` (`user_prefix`, `make_headers`) | Phase 2 keeps these as account-owned configuration; transport header use is Phase 3. |
| Account pool and deterministic selection | Architecture / plan | `GWR-ARCH-001` Â§Â§17â€“18; `GWR-PLAN-001` P02-T02/T03 | New implementation; neither reference is a production-ready pool. |

Implemented P02 rewrite notes:

- The Go reference's mutable `CookieStore`, `.cookies` cache directory, and
  secret-bearing logs were not ported. This runtime never writes credentials;
  it reads only operator secret files and retains immutable snapshots.
- The Python reference's global mtime cache and fallback-to-old-cookie error
  behavior were rewritten. A failed reload preserves the last valid snapshot
  for existing callers but reports an error to the caller that requested the
  reload; secret values are not logged.
- The Python reference's SHA-1 SAPISIDHASH wire compatibility is selectively
  ported, while static build labels, static models, non-stream streaming
  fallback, and sleep-based retry are excluded.

## Future source routing

| Area | Primary direct source |
|---|---|
| Bootstrap, session fields, model discovery, upload, generated media | Go `internal/modules/providers/gemini_service.go`, `gemini_upload.go`, `gemini_chat_session.go`, and their tests |
| True stream framing and retry prefix behavior | Python `gemini_web2api/gemini.py` |
| Canonical request/content conversion | Go provider DTO code and Python response/content mapping code |
| Tool envelope ideas only | Both repositories; strict new parser/validator required |

Reference code inspections will be expanded before each dependent task.

## Phase 3 sources

| New behavior | Source repository/file | Source location | Inheritance / required rewrite |
|---|---|---|---|
| Direct reverse HTTP request headers and cancellation | Go `gemini-web-to-api` | `internal/modules/providers/gemini_service.go` (`refreshSessionToken`, `GenerateContent`) | Select request-header/session ideas only; remove body logging, generic request behavior, and permissive redirects. |
| Account path, `X-Goog-AuthUser`, cookie/SAPISIDHASH, proxy | Python `gemini-web2api` | `gemini_web2api/gemini.py` (`_account_prefix`, `_build_headers`, `_get_httpx_client`) | Port only into fixed Gemini Web transport; no static build label/default model or non-stream fallback. |
| Bootstrap field extraction | Go `gemini-web-to-api` | `internal/modules/providers/gemini_service.go` regex definitions and `refreshSessionToken` | Replace defaults for push ID/language/build label with explicit optional discovery results and profile validation. |
| Session refresh/rotation lifecycle | Go `gemini-web-to-api` | `internal/modules/providers/gemini_service.go` (`startAutoRefresh`, `RotateCookies`, `Close`) | Use atomic snapshots, context, safe errors, and `sync.Once`; do not persist rotated cookies to an unsafe cache. |
| Private generate RPC, form/query keys, and verified payload positions | Go `gemini-web-to-api` | `internal/modules/providers/gemini_service.go` (`EndpointGenerate`, `buildGenerateInner`, response parsing) | Carry only observed protocol facts into fixed profile v1; replace unnamed array offsets with named constants and do not retain its default-model behavior. |
| Private generate RPC, form/query keys, and stream record shape | Python `gemini-web2api` | `gemini_web2api/gemini.py` (`_build_payload`, `_get_url`, `_extract_texts_from_line`) | Cross-check RPC/form framing; exclude static `gemini_bl`, static model IDs, fallback stream simulation, and sleep retry. |
| Profile isolation and fixture-version rule | Architecture / plan | `GWR-ARCH-001` section 22; `GWR-PLAN-001` P03-T04 | New fixed profile implementation. No profile registry or automatic profile adaptation is permitted. |

## Phase 4 sources

| New behavior | Source repository/file | Source location | Inheritance / required rewrite |
|---|---|---|---|
| Account-scoped bootstrap model discovery | Go `gemini-web-to-api` | `internal/modules/providers/gemini_service.go` (`refreshModels`, `ListModels`) | Preserve dynamic extraction idea, but use atomic per-account last-known-good records with timestamps and no static cached model source. |
| Exact model lookup behavior | Go `gemini-web-to-api` | `internal/modules/providers/gemini_service.go` (`resolveAvailableModel`) | Keep only strict exact-ID matching; reject its prefix convenience and all first-cached/default fallback behavior. |
| Static model-map anti-pattern | Python `gemini-web2api` | `gemini_web2api/models.py` (`MODELS`, `resolve_model`) | Explicitly excluded: static model table and unknown-model fallback are incompatible with MOD-001..005 and REV-011. |
| Dynamic capability router and LKG policy | Architecture / plan | `GWR-ARCH-001` sections 19-21; `GWR-PLAN-001` P04 | New reverse-only registry/resolver/probe design; no external model discovery. |
| Lightweight reverse model request | Go `gemini-web-to-api` | `internal/modules/providers/gemini_service.go` (`GenerateContent`, form/query construction) | Reuse only the private Gemini Web transport framing through profile v1; do not port default model, retry sleep, response logging, or generic provider behavior. |
| Form framing cross-check | Python `gemini-web2api` | `gemini_web2api/gemini.py` (`_build_payload`, `_get_url`) | Confirm `f.req`/XSRF/query framing while excluding static build/model values and non-stream fallback. |

## Phase 5 sources

| New behavior | Source repository/file | Source location | Inheritance / required rewrite |
|---|---|---|---|
| Text/file request payload and session query framing | Go `gemini-web-to-api` | `internal/modules/providers/gemini_service.go` (`buildGenerateInner`, `GenerateContent`) | Use only profile-owned positions, dynamically discovered session values, and exact resolved model; remove first-cache/default selection and body logging. |
| Conversation continuation metadata | Go `gemini-web-to-api` | `internal/modules/providers/gemini_chat_session.go` (`buildMetadata`) | Port account-sticky continuation tuple only after validating account/model/profile state. |
| Alternate request framing reference | Python `gemini-web2api` | `gemini_web2api/gemini.py` (`_build_payload`, `_get_url`) | Cross-check form/envelope behavior; exclude static mode/model tables, language/build defaults, and sleep retry. |
| Non-stream record decoding | Go `gemini-web-to-api` | `internal/modules/providers/gemini_service.go` (`parseResponse`, generated-media parsing) | Use named profile positions and safe parse errors; do not log response samples or generic URL-scan media. |
| Canonical reverse service and route | Architecture / plan | `GWR-ARCH-001` request flow; `GWR-PLAN-001` P05 | New one-provider, one-engine composition. No compatibility route or provider interface/registry. |

Implemented P05 rewrite notes:

- The Go reference's `cachedModels[0]`, default model behavior, permissive
  parser fall-through, response samples in errors, and generic image URL scan
  were excluded. The only model comes from the account-scoped resolver; parse
  failures are safe typed errors.
- The Python reference's static model/build data, delayed non-stream fallback,
  and sleep retry were excluded. Form/query framing is reused only through the
  fixed v1 profile with dynamic session data.
- The direct references do not provide stable evidence for canonical
  reasoning, temperature, output-token, or image-output mappings. P05 rejects
  those options explicitly rather than inventing a private value or ignoring a
  caller request.

## Phase 6 sources

| New behavior | Source repository/file | Source location | Inheritance / required rewrite |
|---|---|---|---|
| Incremental stream chunk buffering and cumulative-prefix deltas | Python `gemini-web2api` | `gemini_web2api/gemini.py` `generate_stream` lines 225â€“270 | Preserve incremental upstream chunk handling and prefix comparison only. Replace string-only line buffering with bounded byte framing; exclude HTTPX-missing non-stream fallback, static config, logs, and `time.sleep`. |
| `wrb.fr` outer/inner payload extraction | Python `gemini-web2api` | `gemini_web2api/gemini.py` `_extract_texts_from_line` lines 159â€“179 | Cross-check outer record/inner candidate traversal against profile v1. Replace length heuristic and silent parse discard with named positions and typed protocol errors. |
| Canonical event order and terminal invariant | Architecture / plan | `GWR-ARCH-001` sections 24 and API contract test sequence; `GWR-PLAN-001` P06 | New canonical runtime/SSE mapping. Preserve current DTO/event types; no public adapter or stream simulation. |

Phase 6 exclusions: the Python source's fallback to buffered `generate`, its
static model/build fields, raw error logging, and sleep retry are not ported.
Any parser mismatch must become `upstream_protocol_changed` or
`stream_decode_failed`, never a fabricated delta.

## Phase 7 sources

| New behavior | Source repository/file | Source location | Inheritance / required rewrite |
|---|---|---|---|
| Authenticated content-push upload form | Go `gemini-web-to-api` | `internal/modules/providers/gemini_upload.go` (`uploadFile`, `uploadRequestFiles`) | Reuse only the Gemini Web content-push endpoint/header concepts. Replace file-path reads, unbounded input, response-body error text, and caller-owned cookies with canonical inline data, fixed limits, opaque credential transport, and safe typed errors. |
| Structured generated-media slot and trusted redirect idea | Go `gemini-web-to-api` | `internal/modules/providers/gemini_service.go` (`extractGeneratedImages`, `downloadGeneratedImage`, `generatedImageHTTPClient`) and `generated_media_test.go` | Preserve structured-slot-only media and exact trusted-host validation. Rewrite redirect handling as explicit per-hop validation before an authenticated request; reject all untrusted redirects without forwarding cookie/authorization. |
| Resumable upload cross-check | Python `gemini-web2api` | `gemini_web2api/multimodal.py` (`upload_image`) | Cross-check content-push/session-token dependency only. Exclude static fallback Push-ID/Pctx values, global cache, raw URL logging, arbitrary remote fetch, and unbounded response handling. |

Phase 7 exclusions: neither reference's arbitrary local-path input, permissive
MIME detection, raw upload/media error bodies, static upload tokens, or
untrusted redirect behavior is ported. The only outbound media/upload path is
the fixed reverse transport and exact Gemini Web media hosts.

## Phase 8 source and contract audit

CP-001 is `APPROVED_WITH_CONSTRAINTS` as of 2026-07-31. Only the optional
canonical `tools` field is authorized. The implementation below is a strict
rewrite, not a port of either reference's permissive tool behavior.

| New behavior | Source repository/file | Source location | Inheritance / required rewrite |
|---|---|---|---|
| Prompt-level tool declaration and fenced output | Python `gemini-web2api` | `gemini_web2api/tools.py` (`messages_to_prompt`, `build_tool_prompt`, `parse_tool_calls`) | Reference only for the fact that Gemini Web tools are prompt emulation. Exclude raw-JSON fallback, alternate fence forms, unbound calls, silent parse discard, image truncation, and any execution implication. |
| Tool declaration/schema and result bridge | Go `gemini-web-to-api` | `internal/modules/openai/{dto/openai_dto,openai_service}.go` | Reference only for explicit per-request declaration/schema ownership. Exclude its OpenAI adapter, provider interface, raw JSON extraction, and fabricated `{}` fallback tool calls. |
| Approved canonical contract | Current repository | `internal/domain/{request,tool,content}.go`, `api/internal-v1.openapi.yaml` | CP-001 supplies optional per-request declarations only. Existing ToolCall/ToolResult parts remain history/output parts, never an inferred declaration source. |

### Phase 8 implementation classification

| Classification | Behavior | Direct basis / disposition |
|---|---|---|
| Go inheritance | Per-request declaration ownership and response mapping shape | Use only name/description/schema ownership from `openai_dto.go`; do not import the OpenAI adapter or its tool-choice surface. |
| Python inheritance | Declaration-to-prompt and historical call/result transcript concepts | Use only the concept from `tools.py`; rewrite format as nonce-bound `<GWR_TOOL_CALLS>` and keep it inside the reverse runtime. |
| New implementation | `tool_emulation.go`, `tool_schema.go`, `tool_prompt.go`, `tool_parser.go`, and focused request/runtime wiring | Bounded declaration/schema validation, random request nonce, single strict envelope parser, history encoding, and byte-delta filtering. No generic tool registry or executor is introduced. |
| Explicit exclusions | Raw JSON detection, malformed-argument `{}` fallback, fabricated calls, silent parser discard, full-response tool streaming, delays, and tool execution | Present in one or both references and prohibited by GWR-ARCH-001 and the approved constraints. |

The previous contract blocker is resolved only for the approved `tools` field.
No other CP-001 expansion is implied. In particular, the implementation does
not inherit raw JSON extraction, `{}` fallback arguments, fabricated calls,
full-response tool streaming, delay loops, tool execution, an OpenAI adapter,
or `tool_choice`.

## Phase 9 sources

| New behavior | Source repository/file | Source location | Inheritance / required rewrite |
|---|---|---|---|
| HTTP lifecycle and graceful shutdown | Go `gemini-web-to-api` | `internal/server/server.go` general server lifecycle only | Use only the general lifecycle idea. Replace framework/public/docs/CORS wiring with a standard-library server around fixed canonical routes. |
| Backend service authentication | Architecture / plan | `GWR-ARCH-001` API-006/API-008 and SEC-001..004 | New digest-only bearer implementation. No reference query token, public login, cookie, or provider behavior is inherited. |
| Model/account/admin operation shapes | Current repository OpenAPI/domain | `api/internal-v1.openapi.yaml`, `domain/{model,account,error}.go` | New API-to-runtime wiring using existing schemas only. No private model/session fields or route additions. |
| Health/readiness | Go reference plus architecture | Reference health concept; GWR health section | New readiness rule: fixed valid profile plus ready reverse account. Exclude provider registry/public diagnostics/private session data. |

Phase 9 exclusions: permissive CORS, public compatibility routes, browser
authentication, tokens in query strings, token/plaintext logs, direct API-to-
credential-store access, generic provider administration, and any official
inference fallback.



## Phase 10 sources

| New behavior | Source repository/file | Source location | Inheritance / required rewrite |
|---|---|---|---|
| Structured operational logging | Architecture and plan | GWR-ARCH-001 OBS-001..003 and SEC-005..008; GWR-PLAN-001 P10-T01 | New typed safe logger. The Go reference's public request/body logging is explicitly excluded. |
| Reverse stream timing | Current repository | internal/geminiweb/provider_stream.go ProviderStreamResult.FirstUpstreamRecordLatency | Reuse only the concrete reverse-record timing fact; do not invent a response-start or synthetic-delta timer. |
| Session/account aggregates | Current repository | internal/geminiweb/session_refresh.go and internal/accounts/pool.go | New boolean/aggregate hook wiring only; no session or credential value is exported. |
| Metrics and operator runbook | Architecture and plan | GWR-ARCH-001 metrics list and SEC-007/008; GWR-PLAN-001 P10-T02/T03 | New fixed in-process metrics and documentation. No generic registry, trace exporter, public metric endpoint, or fallback metric mutation is inherited. |

Phase 10 exclusions: arbitrary structured maps, error serialization, request or
response payload logging, trace exporters, debug endpoints, account/model/user
metric labels, generic provider metrics, browser diagnostics, and metrics
routes are not implemented.

## Phase 11 sources

| New behavior | Source repository/file | Source location | Inheritance / required rewrite |
|---|---|---|---|
| Container baseline | Go `gemini-web-to-api` | `Dockerfile` | Reuse only the multi-stage, non-root, and healthcheck ideas. Add narrow context, read-only runtime controls, tmpfs, file secret mounts, safe diagnostics, and no host port; exclude reference environment credentials and mutable home/cache behavior. |
| Runtime host allowlist | Current repository | `internal/geminiweb/transport.go`, `client.go`, `upload.go`, `internal/security/media_hosts.go` | Direct code evidence for the five exact reverse/account/upload/media hosts. No README or guessed wildcard/CIDR source is used. |
| Kubernetes FQDN enforcement | Cilium official documentation | DNS/FQDN CiliumNetworkPolicy syntax and DNS-proxy prerequisite | Use only CRD syntax to express the direct-code host list. Standard NetworkPolicy remains default deny; a cluster without Cilium fails closed. |
| Replica/account strategy | GWR-ARCH-001 ADR-004 and current account pool | ADR-004; `internal/accounts/limiter.go` | New deployment restriction: one `Recreate` replica/static shard and documented future mutually-exclusive shard or reviewed lease. No reference process-local limiter is treated as distributed coordination. |

Phase 11 exclusions: published host ports, public ingress/load balancers,
credential environment values, mutable credential image layers, unrestricted
egress, FQDN wildcards, official Gemini/Vertex destinations, browser tooling,
and multi-replica use of one account shard are not implemented.

## Phase 12 correction and audit sources

| Behavior | Source | Audit result |
|---|---|---|
| API composition visibility | Go package visibility rule and existing canonical API | A delivery-only `internal/api` facade was added after the first Phase 12 compile exposed the nested `internal` import violation. It re-exports fixed constructors/types only; no runtime route/provider behavior changed. |
| Source inheritance / attribution | Reference `LICENSE`, `go.mod`, `pyproject.toml`, and direct code paths named above | Both references are MIT licensed and remain non-dependencies. `NOTICE` records attribution; README claims remain excluded. |
