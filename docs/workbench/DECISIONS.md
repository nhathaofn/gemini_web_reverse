# Decisions

| ID | Decision | Rationale / source | Status |
|---|---|---|---|
| D-001 | Use Go as the runtime base. | ADR-001 | fixed |
| D-002 | Expose only canonical internal HTTP JSON and SSE contract. | ADR-002, API contract | fixed |
| D-003 | Use one concrete `GeminiWebReverseProvider` in production. | REV-001, REV-006 | fixed |
| D-004 | Use true private-protocol upstream streaming. | ADR-003, STR-001..007 | fixed |
| D-005 | Keep full conversation history in the backend and only return upstream continuation state. | ADR-006, CON-* | fixed |
| D-006 | On reverse failure, retry/refresh/rotate/cooldown or return error; never use an alternate provider. | ADR-007, REV-003 | fixed |
| D-007 | Treat account credential snapshots as immutable and atomically replaceable. | ACC-003..004 | selected for P02-T01 |
| D-008 | Do not change the canonical contract during implementation without an approved proposal. | User instruction, REV-009 | fixed |
| D-009 | Fail closed when profile v1 lacks evidence for a canonical private-option mapping. | P05 direct-source review, SYS-006 | fixed |
| D-010 | Stream bytes are framed incrementally; retry never concatenates a mismatched cumulative prefix. | ADR-003, STR-001..005 | fixed |
| D-011 | Do not expose or enable canonical remote-URL upload input until an approved contract and dedicated SSRF policy exist. | MED-001..005, current canonical Part contract | fixed |
| D-012 | Canonical generated media is guarded base64 metadata, never a private Gemini Web URL. | MED-006..008, REV-010 | fixed |
| D-013 | Do not infer tool declarations, allowlists, or JSON Schemas from message content or metadata. | TOOL-001..005, CP-001, Phase-8 entry audit | fixed |
| D-014 | Accept CP-001 only for optional `tools` with `name`, optional `description`, and required `input_schema`. | Owner authorization 2026-07-31 | fixed |
| D-015 | Reject reverse-unsupported canonical generation options before account selection and model resolution. | F-002, option matrix, no silent option drop | fixed |
| D-016 | Do not define a response-ID or finish-reason private index without sanitized fixture/direct-source proof; the canonical fields remain optional and absent when unverified. | F-003, CP-002/PP-001 | fixed with constraints |
| D-017 | Every loaded configuration key must be validated and affect a documented production behavior or be removed. | F-005 configuration inventory | fixed |

## D-010 â€” Byte-framed stream parser and prefix-safe retry

The Python reference proves that Gemini Web stream responses contain
cumulative candidate content and must be processed as chunks arrive. Its
fallback to a buffered non-stream response and sleep-based retries are
excluded. The runtime will retain only emitted cumulative prefixes; any
same-account retry must reproduce those prefixes exactly before producing a
new delta. A mismatch terminates the stream rather than joining two answers.
## D-009 â€” Profile v1 fails closed for unsupported private option mappings

Date: 2026-07-31

The direct reference code demonstrates a private reasoning slot but does not
provide a stable, account-discovered mapping from canonical
`reasoning_effort`, temperature, output-token, or image-output options to
reviewed v1 values. The request builder will therefore accept only semantics
that v1 can encode from evidence and return a typed safe error for unsupported
options. It must not silently ignore them, insert a guessed magic value, or
fall back to another model/provider. Later profile evidence may extend this
through a versioned fixture regression.

## D-011 â€” No implicit remote upload URL

The current canonical content contract offers inline base64 and internal file
references only. Although configuration contains an inherited remote-URL flag,
the runtime rejects it: enabling a future feature without an explicit DTO,
source-approved fetch policy, and tests would create an arbitrary egress path.

## D-012 â€” Guarded generated media representation

The decoder may retain structured Gemini Web media URL metadata as an internal
protocol fact. Before canonical conversion, the concrete account-bound reverse
provider validates each exact HTTPS host and redirect hop, retrieves bounded
bytes with account credentials only after validation, and emits base64/MIME/
actual-size/source metadata. This prevents private URLs and credential-bearing
redirects from crossing either API boundary.

## D-013 - Tool declaration information must be contractual

Date: 2026-07-31

The strict tool-emulation requirements need caller-provided declarations,
allowlisted names, and JSON Schemas. The runtime must never derive semantics
from message parts or metadata. CP-001 has since approved the sole required
`tools` field; all other contract additions remain unapproved.

## D-014 - CP-001 constrained approval

Date: 2026-07-31

The owner approved exactly `GenerateRequest.tools[]`, with `name`, optional
`description`, and required `input_schema`. No `tool_choice`, execution
framework, provider path, event change, or error-code change accompanies the
approval. Tool emulation remains globally disabled by default and must be
enabled both by configuration and the request opt-in.

## D-015 - Tool emulation is text-path policy, not a native model capability

Date: 2026-07-31

The Phase 8 prompt/parser layer needs a text-capable reverse model but does
not use a native function-call protocol. Model resolution therefore must not
require `CapabilitySet.ToolEmulation`; doing so would make valid dynamically
discovered text models ineligible without protocol evidence. The runtime still
requires global configuration and request-level opt-in before it creates a
tool plan.

## D-016 - One nonce-bound envelope and bounded schema subset

Date: 2026-07-31

Each request may yield at most one `<GWR_TOOL_CALLS>` envelope with the
cryptographically generated request nonce. The implementation accepts a
bounded strict JSON Schema object profile (object, array, scalar types and
documented validation keywords) rather than silently ignoring unsupported
schema semantics. Invalid declarations map to `invalid_request`; invalid
model envelopes/arguments map to the existing `tool_parse_failed` code with a
stable safe reason in existing stream-event metadata.



## D-017 - Observability is a typed fixed boundary

Date: 2026-07-31

P10 uses typed request, HTTP, lifecycle, and metric methods rather than an
arbitrary log-field map, generic metric registry, or caller-provided labels.
This preserves required safe fields while making prompt/body/header/credential/
session/tool-content serialization structurally unavailable. Unsafe identifier
and unknown error-code values are replaced with fixed safe values. The
in-process metrics object intentionally has no API route.

## D-018 - Production diagnostics fail closed

Date: 2026-07-31

Production invokes runtime/debug.SetTraceback("none"), payload logging is
rejected in every environment, and tracing is rejected until an exporter can
prove it never serializes a credential snapshot or private reverse data. The
fixed internal route inventory contains no debug or metrics endpoint.

## D-019 - Kubernetes egress is exact-FQDN Cilium policy and fails closed

Date: 2026-07-31

Native Kubernetes NetworkPolicy cannot constrain an egress destination by
FQDN. The runtime manifests therefore combine standard default-deny policy
with a Cilium DNS/FQDN policy for only the five hosts directly used by the
reverse transport, account bootstrap, upload, and trusted-media code. Cilium
DNS-proxy enforcement is a production prerequisite; without it, runtime egress
remains denied rather than falling back to a CIDR/wildcard/open internet rule.
The backend policy is intentionally scoped to an explicit runtime-only pod
label so unrelated backend workloads are not silently broken or granted a
Gemini Web path.

## D-020 - Use a delivery-only API facade for Go internal visibility

Date: 2026-07-31

Go forbids `internal/app` from importing the nested
`internal/api/internal` package directly. `internal/api/facade.go` therefore
re-exports only the fixed server, route, and authorizer constructors/types to
the composition root. It has no route selection, credential access, raw Gemini
HTTP construction, provider interface, or fallback behavior; the nested API
implementation remains the canonical handler owner.

## D-021 - F-003 optional fields without invented protocol data

Date: 2026-07-31

The owner approved CP-002 / PP-001 with constraints. `conversation.response_id`
and `event.finish_reason` are optional canonical fields. The runtime may emit a
value only when the active reverse decoder has a verified upstream fact; with
the current reviewed profile both fields remain absent. The repository's
existing `omitempty` convention is retained for non-stream conversation state
and streaming terminal events.

No request ID, conversation ID, event ID, timestamp, generated UUID,
tool-call ID, EOF, cancellation, or compatibility-layer value may substitute
for `response_id` or `finish_reason`. Terminality remains determined by
`response.completed` or `response.failed`. No private payload index, route,
event type, provider wiring, or inference mechanism is added. A future field
implementation requires new direct evidence, a named protocol-profile field,
sanitized fixtures, and regression tests.
