# Source inheritance

| New area | Source repo/file | Port type | Changes |
|---|---|---|---|
| Phase 0 guardrails | None | New implementation | Derived directly from GWR-ARCH-001 and GWR-PLAN-001. |
| Phase 1 canonical contract | None | New implementation | Derived directly from GWR-ARCH-001 and GWR-PLAN-001. |

Phase 0 and Phase 1 require no reverse-protocol implementation. No code was
read or ported from a reference repository, and no reference README was read.

| New file/function | Source repo/file | Port type | Changes |
|---|---|---|---|
| `internal/geminiweb/credential.go` | Python `gemini_web2api/gemini.py` (`load_cookie`) and Go `gemini_service.go` (`cleanCookie`, `CookieStore`) | selective rewrite | Strict JSON/raw-cookie normalization; opaque values; no mutable global or secret logging. |
| `internal/geminiweb/cookie_store.go` | Python `gemini_web2api/gemini.py` (`load_cookie`) | selective rewrite | mtime detection with atomic immutable snapshots, strict file-mode policy, and no disk cache writes. |
| `internal/geminiweb/sapisid.go` | Python `gemini_web2api/gemini.py` (`make_sapisidhash`) | direct algorithm port | Request-time protocol hash only; no secret output. |
| `internal/accounts/*` | `GWR-ARCH-001` account-pool policy | new implementation | Deterministic health/cooldown/semaphore/sticky selector; one reverse-account kind only. |
| `internal/geminiweb/{transport,client}.go` | Go `gemini_service.go` and Python `gemini.py` HTTP/header code | selective rewrite | Fixed host allowlist, explicit per-account proxy, strict redirect policy, opaque credentials, contexts, and safe errors; no browser or generic upstream URL. |
| `internal/geminiweb/{bootstrap,session*}.go` | Go `gemini_service.go` bootstrap/refresh/rotation lifecycle | selective rewrite | Dynamic fields become immutable atomic account snapshots; no static build label/model or persisted rotation cache. |
| `internal/geminiweb/protocol/*` | Go `gemini_service.go` payload/response positions and Python `gemini.py` request/record framing | constrained rewrite | One fixed profile with named facts and fixture version; no registry, static model, stream fallback, or automatic protocol repair. |
| `internal/models/{registry,discovery,capability}.go` | Go `gemini_service.go` dynamic model refresh | constrained rewrite | Per-account atomic LKG snapshots, dedupe/timestamps and conservative inferred facts; no cached first model or static model map. |
| `internal/models/{resolver,scoring}.go` | Go exact lookup plus architecture routing requirements | safety rewrite | Exact refreshes once and fails without fallback; policy ranking uses discovered capability evidence and deterministic IDs, never HTML order. |
| `internal/models/probe.go` and `internal/geminiweb/model_probe.go` | Go/Python private form/query request framing | constrained rewrite | Concrete Gemini Web-only probe is rate-limited/cache-coalesced; it confirms availability/text without inventing optional capabilities. |
| `internal/geminiweb/{request_builder,conversation}.go` | Go `gemini_service.go` `buildGenerateInner`, Go `gemini_chat_session.go` `buildMetadata`, Python `gemini.py` `_build_payload`/`_get_url` | constrained rewrite | Profile-owned positions only, dynamic session/model facts, validated sticky continuation, no static model/build fields and no silent option mapping. |
| `internal/geminiweb/response_decoder.go` | Go `gemini_service.go` `parseResponse` and generated-media parsing, Python `gemini.py` record parsing | safety rewrite | Strict anti-XSSI/record/`wrb.fr` decoding with named facts; no response samples, permissive fall-through, or generic URL scan. |

## Response-ID and terminal-reason exclusion

The direct source review did not establish an upstream private response-ID or
terminal finish-reason position. The Go reference extracts `cid` and candidate
choice information but initializes its `rid` value empty; its continuation
request tuple is not evidence for an incoming position. The Python reference
generates compatibility-facing response IDs and terminal reasons and is not
upstream evidence. Local fixtures likewise prove only the reviewed
conversation/choice/text facts. Consequently neither behavior was inherited;
CP-002/PP-001 records the owner-approved optional/omit-only F-003 contract
boundary; no private index or synthetic value was added.
| `internal/geminiweb/provider.go`, `internal/runtime/*`, `internal/api/internal/*` | GWR-ARCH-001 canonical request flow and GWR-PLAN-001 P05 | new implementation | One concrete Gemini Web reverse provider per account binding; exact canonical route with no compatibility/provider router/fallback. |
| `internal/geminiweb/{stream_decoder,stream_state,provider_stream}.go` | Python `gemini_web2api/gemini.py` (`generate_stream`, `_extract_texts_from_line`) | safety rewrite | Bounded byte framing and strict named-profile records replace permissive line discard/non-stream fallback; same-account retry keeps only exact cumulative prefixes. |
| `internal/runtime/{stream,cancel}.go`, `internal/api/internal/{stream,cancel}.go` | GWR-ARCH-001 streaming contract and GWR-PLAN-001 P06 | new implementation | Canonical sequence/SSE flush/cancellation use one reverse provider; no token splitting, timing-generated output, or fake cancel success. |
| `internal/geminiweb/upload.go` | Go `gemini_upload.go` (`uploadFile`) and Python `multimodal.py` (`upload_image`) | safety rewrite | Fixed account-bound content-push only; strict base64/MIME/count/size validation replaces path input, static upload tokens, arbitrary URL input, and raw response logging. |
| `internal/geminiweb/media.go`, `internal/security/{body_limit,ssrf,media_hosts}.go` | Go `gemini_service.go` (`extractGeneratedImages`, `downloadGeneratedImage`) and `generated_media_test.go` | safety rewrite | Structured media only, exact-host per-hop redirect checks before auth, bounded/MIME-validated base64 output; excludes generic URL scanning and cookie forwarding to untrusted redirects. |

## Phase 8 tool emulation

The direct source files Python `gemini_web2api/tools.py` and Go
`internal/modules/openai/{dto/openai_dto,openai_service}.go` were re-read on
2026-07-31. CP-001 then authorized only optional per-request
`GenerateRequest.tools[]` declarations.

| New file/function | Source repo/file | Port type | Changes |
|---|---|---|---|
| `internal/domain/tool.go`, request/OpenAPI tool surface | Go DTO declaration structure | constrained new contract implementation | Keeps only name, optional description, and object schema ownership; no OpenAI shape, `tool_choice`, provider, or credentials. |
| `internal/geminiweb/tool_prompt.go` | Python `tools.py` declaration-to-prompt concept | strict rewrite | Random request nonce and a single explicit envelope replace markdown/raw-JSON conventions. |
| `internal/geminiweb/tool_emulation.go`, `tool_schema.go`, `tool_parser.go` | Both references only as problem evidence | new security implementation | Request-scoped allowlist, bounded schema profile, exact nonce/envelope parser, size/depth limits, and no fallback call fabrication. |
| historical conversion in `conversation.go` | Python assistant-call/tool-result history concepts | strict rewrite | Tagged JSON history requires a prior assistant call ID and validated declared arguments; tool result is not merged with ordinary user/system text. |
| provider/runtime stream wiring | Existing Phase 5-6 concrete reverse path | constrained integration | Parser receives true upstream deltas after cumulative decoding; it never calls non-stream generation, buffers the whole answer, delays chunks, or executes a tool. |

Explicit exclusions from both reference repositories are malformed-argument
`{}` repair, fallback/fabricated calls, raw JSON/fence detection, silent parse
discard, full-response simulated streaming, execution, generic registries,
OpenAI adapter behavior, and `tool_choice`.

## Phase 9 internal API and health

| New file/function | Source repo/file | Port type | Changes |
|---|---|---|---|
| `internal/api/internal/server.go`, `internal/app/lifecycle.go` | Go server lifecycle concepts | safety rewrite | Standard-library listener with generated request IDs, body/time bounds, shutdown, and no CORS/public route layer. |
| `internal/security/service_token.go`, `internal/api/internal/auth.go` | Architecture/plan service-auth requirements | new implementation | SHA-256 digest-only secrets, constant-time role checks, no query credential support, and explicit development-loopback escape hatch only. |
| `internal/api/internal/{models,accounts,health}.go`, runtime safe operations | Existing canonical OpenAPI/domain plus account/model code | constrained new wiring | Exposes only existing safe fields and concrete same-account maintenance; no cookie, build/session, provider selector, or generic admin abstraction. |
| `internal/geminiweb/health.go` | Active protocol profile implementation | constrained new wiring | Exports only boolean profile validity so readiness cannot leak private profile facts. |

Phase 9 explicitly excludes reference public endpoints, framework CORS,
credential/browser authentication, query tokens, operational raw-error
reports, provider registries, and all non-reverse inference mechanisms.

## Phase 10 observability

| New file/function | Source repo/file | Port type | Changes |
|---|---|---|---|
| `internal/observability/{logger,redact,runtime_safety}.go` | Architecture and plan observability/security requirements | new implementation | Typed safe fixed-field logging and production traceback suppression; excludes reference request/body logging, trace export, and debug endpoints. |
| `internal/observability/metrics.go` and runtime/session/account wiring | Current concrete reverse provider stream result and account/session state | constrained new integration | Reuses only safe timing/boolean/count facts; no generic registry, payload label, provider label, or metrics route. |
| `docs/{OPERATIONS,SECURITY-MODEL}.md` | GWR-ARCH-001 and GWR-PLAN-001 | new documentation | Documents only operator-provisioned reverse runtime operations; no source README claim or alternate provider procedure. |

## Phase 11 deployment and egress

| New file/function | Source repo/file | Port type | Changes |
|---|---|---|---|
| `Dockerfile`, `compose.yml`, `deploy/docker/*` | Go `gemini-web-to-api/Dockerfile` | safety rewrite | Keeps the multi-stage/non-root/healthcheck concepts only. Adds narrow context, read-only rootfs, tmpfs, file secrets, safe traceback, resource limits, and no published port; excludes environment credentials and mutable cache/home behavior. |
| `deploy/kubernetes/{network-policy,backend-network-policy}.yaml` | Current reverse/upload/media source plus Cilium DNS/FQDN policy syntax | constrained new implementation | Host list comes only from `transport.go`, `client.go`, `upload.go`, and `media_hosts.go`; standard default deny and Cilium exact FQDN policy replace broad egress, CIDR guessing, and wildcard rules. |
| Kubernetes workload/service/PDB/runbooks and deployment regression | ADR-004, current account limiter, architecture/plan | new implementation | One static primary shard and `Recreate` avoids pretending the process-local limiter is distributed; documents future mutually exclusive shards/reviewed lease. |

Phase 11 explicitly excludes public ingress, host ports, official Gemini/Vertex
egress, browser tooling, secret environment values, containerized credential
acquisition, provider selection, and uncontrolled replicas sharing an account.

## Phase 12 source audit

On 2026-07-31, the direct source map was audited against the reference code
trees and their license files rather than their README files. Both
`gemini-web-to-api` and `gemini-web2api` are MIT licensed; their attribution
and permission notice are retained in `NOTICE`.

The Go module does not import either reference project. Direct inheritance is
limited to the source-map classifications: one SAPISIDHASH algorithm port,
selective/constrained rewrites for private-protocol mechanics, and
architecture-driven new implementations around them. The audit reconfirms that
the public compatibility/provider/browser/credential/fallback behavior of the
references is excluded. See
`docs/workbench/PHASE-12-SOURCE-INHERITANCE-AUDIT.md` for the reviewed evidence
and classification.

The Phase 12 compile correction `internal/api/facade.go` is a new local
delivery-only facade required by Go nested-`internal` visibility. It re-exports
the fixed canonical API constructors/types to `internal/app`; it has no source
inheritance from either reference and does not change the API-to-runtime or
runtime-to-reverse-provider path.
