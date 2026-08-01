# Phase 8 Implementation Gate

Date: 2026-07-31

## Authorization and source evidence

CP-001 is `APPROVED_WITH_CONSTRAINTS`. It authorizes only optional
`GenerateRequest.tools[]` entries with `name`, optional `description`, and
required object `input_schema`. No route, existing event field/type, error
code, provider, credential, cookie, `tool_choice`, or execution surface was
added.

The implementation was based on direct source review, not README material:

- Go `references/gemini-web-to-api/internal/modules/openai/{dto/openai_dto,openai_service}.go` for per-request declaration ownership and response-shape ideas only;
- Python `references/gemini-web2api/gemini_web2api/tools.py` for prompt-level emulation and history concepts only;
- existing Phase 5-6 code for the concrete reverse request and real upstream byte stream.

Excluded source behavior: raw JSON detection, alternate permissive fences,
malformed `{}` argument fallback, fabricated calls, silent parse discard,
full-response tool streaming, delay loops, runtime execution, generic
registries, OpenAI adapter behavior, and `tool_choice`.

## Code-reading integration audit

| Required link | Code-inspected implementation |
|---|---|
| Canonical request | `domain.DecodeGenerateRequest` and `GenerateRequest.Validate` accept only approved `tools[]`, require opt-in when supplied, and preserve no-tools behavior. |
| Declaration validation | `ToolDeclarationValidator` validates name uniqueness, size/depth limits, and a strict bounded object-schema profile. |
| Request-local context | `PrepareToolEmulation` creates one `crypto/rand` nonce plan for enabled declarations; plan data is not a canonical DTO or credential channel. |
| Prompt encoder | `BuildGenerateReverseRequest` passes the plan only to `ToolRequestPlan.EncodePrompt`, then uses the existing fixed Gemini Web reverse payload/profile. |
| Historical input | `compileCanonicalInput` emits tagged assistant-call and linked tool-result history only under a validated plan. |
| Concrete provider | `GeminiWebReverseProvider.Generate` and `.Stream` accept the same immutable plan and remain the only inference provider. |
| True stream | `provider_stream.go` still incrementally frames upstream bytes and derives cumulative deltas; runtime feeds only `TextDelta` to `ToolEnvelopeParser`. |
| Strict parse | The parser recognizes one exact nonce-bound envelope, requires JSON object/calls/name/object arguments, allowlisted names, bounds, and schema validity. Raw JSON/markdown stays text. |
| Canonical output | Non-stream valid calls become existing `PartTypeToolCall`; stream valid calls become existing `tool_call.detected` with `tool_call_mode=emulated`. Invalid output becomes existing `tool_parse_failed` and safe event metadata. |
| No execution/fallback | No tool executor, registry, secondary provider, native function API, browser automation, or fallback path is introduced. |

The model resolver treats this as a prompt/parser layer over the reverse text
path, not an unproven native model capability. This prevents a valid
text-capable reverse-discovered model from being incorrectly excluded.

## Test inventory and verification constraint

Written but deliberately not run:

- domain/OpenAPI declaration and opt-in tests;
- declaration/nonce/prompt/parser/schema/history tests;
- raw JSON, malformed envelope, wrong nonce, allowlist, size/depth, and safe-error tests;
- non-stream and true-stream runtime mapping/error/event tests;
- model requirement and event lifecycle regressions.

Phase 12 executed the focused tool/runtime/contract suites and the full
repository suite; all passed. Docker/release work remains a separate external
gate and was not implied by this test result.

## Gate result

`PHASE_8_IMPLEMENTATION_GATE: PASS`

Phase 8 state: `verified`.
