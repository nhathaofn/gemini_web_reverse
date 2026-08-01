# Contract Change Proposals

## Proposal CP-001 - Canonical tool declaration surface

### Approved scope

Status: `APPROVED_WITH_CONSTRAINTS` (2026-07-31)

The project owner authorizes exactly one canonical request addition:

```json
{
  "tools": [
    {
      "name": "search_documents",
      "description": "Search internal documents",
      "input_schema": {
        "type": "object",
        "properties": {
          "query": {"type": "string"}
        },
        "required": ["query"],
        "additionalProperties": false
      }
    }
  ]
}
```

`tools` is optional. Each declaration requires a request-unique `name` and an
`input_schema` JSON Schema object; `description` is optional. Existing callers
without `tools` retain their current behavior.

### Mandatory constraints

- A request with `tools` must set `options.allow_emulated_tool=true`.
- `allow_emulated_tool=true` without tools does not invent a tool or a call.
- No `tool_choice`, route, event type, existing field, error-code, engine,
  provider, credential, or cookie field is authorized by this proposal.
- The runtime emits only validated `tool_call.detected` events and never
  executes a tool.
- If future work needs `tool_choice` or another contract addition, create a
  new proposal and stop that scope pending approval.

### Required implementation and tests

Implement request declaration validation, a request-scoped allowlist and nonce,
strict prompt envelope encoding, strict output parsing, schema validation, and
true-stream integration. Tests cover contract, encoder, parser, schema,
streaming, and security cases; the Phase 12 internal, integration, security,
and full suites passed.

---

## Proposal CP-002 / PP-001 - Evidence gate for response identifiers and terminal finish reason

Status: `APPROVED_WITH_CONSTRAINTS` (2026-07-31, owner approval). The approved
contract clarification is intentionally limited to optionality and absence;
it does not add a protocol field, private index, route, event type, provider,
or inference mechanism.

### Observed upstream evidence

- The sanitized non-stream fixture contains a reviewed `conversation_id` and
  `choice_id`, but no response identifier or terminal finish-reason value:
  `fixtures/response/non_stream_complete.txt`.
- The sanitized stream fixture likewise carries only cumulative text,
  `conversation_id`, and `choice_id`: `fixtures/stream/split_records.txt`.
- `internal/geminiweb/protocol/fields.go` names the reviewed response and
  continuation positions currently supported by fixtures. It contains no
  reviewed response-ID or finish-reason response position.
- `internal/geminiweb/response_decoder.go` extracts only the reviewed facts.
  `internal/geminiweb/stream_decoder.go` and `stream_state.go` preserve a
  response ID or finish reason if a decoder supplies one, but they do not
  manufacture either value.
- Direct source in `references/gemini-web-to-api/internal/modules/providers/
  gemini_service.go` reads `cid` and candidate choice ID, while its `rid`
  local is initialized empty and never extracted. Its
  `gemini_chat_session.go` shows that a continuation request can carry
  `(conversation_id, response_id, choice_id)`, but it is not evidence of the
  response slot that produces `response_id`.
- Direct source in `references/gemini-web2api/gemini_web2api.py` parses only
  text/cumulative text from `wrb.fr`. Its outward response IDs and finish
  reasons are generated compatibility values, so they are not upstream
  evidence and must not be inherited.

### Missing canonical requirement

The locked canonical schemas expose optional `conversation.response_id` and
`event.finish_reason`. The current reviewed private response evidence does not
prove where, or whether, the upstream supplies either semantic value. The
runtime therefore cannot truthfully populate those fields for all responses.

### Compatibility impact

Changing an existing field's meaning, making it mandatory, synthesizing a
value, or removing it would change the locked canonical contract. Guessing a
private payload index could also corrupt sticky conversation continuations or
misreport a terminal state. No caller-visible contract change is made by this
proposal.

### Backend impact and migration

The current backend must tolerate the fields being omitted because both fields
are optional in the locked schema. An omitted `response_id` means that no
verified upstream continuation identifier is available for this response. An
omitted `finish_reason` carries no terminal-reason assertion; terminality
continues to come from the canonical `response.completed` or
`response.failed` event type. Existing routes and request DTOs do not change.
Backend callers must not require either field and must not substitute a local
identifier or a guessed terminal reason during migration.

### Approved contract wording

The owner may approve the following clarification without adding a route,
request field, provider selector, or inference mechanism:

```text
conversation.response_id: optional; absent when the active reverse profile
  does not provide a reviewed upstream response identifier. It is never
  replaced by request_id, conversation_id, event_id, timestamp, UUID, or a
  tool-call identifier.
event.finish_reason: optional; absent when the active reverse profile does not
  provide a reviewed upstream terminal reason. It is never replaced by
  "stop", "length", "cancelled", "error", or "unknown" based on EOF or
  runtime control flow.
Terminality is determined by the canonical event type, not by finish_reason.
```

The repository already represented both fields as optional string fields with
`omitempty` serialization and no `required` entry. The implementation keeps
that convention: absent values are omitted for both non-stream conversation
state and streaming terminal events; `null`, an empty string, and the literal
`"unknown"` are not introduced.

### Test and implementation changes after approval

The approved implementation adds contract assertions for both fields present,
each field independently present, both absent, absent-field acceptance, wrong
types, omit serialization, backend continuation handling, terminal-event
handling, cancellation, and protocol drift. It does not add a named private
protocol field because no fixture or direct source proves one. If future
operator-authorized evidence proves either upstream value, that evidence must
first receive a new versioned protocol profile and sanitized fixture review.
The full regression gate is required before changing the F-003 status.

### Proposed behavior

The approved fail-closed behavior is:

- emit only response facts demonstrated by the active reviewed profile and
  sanitized fixtures;
- leave `response_id` and `finish_reason` absent when the upstream evidence
  does not establish them;
- do not derive either value from request IDs, temporary IDs, timestamps,
  generated UUIDs, text markers, or a compatibility adapter.

Future protocol evidence may extend this behavior only through a named,
fixture-backed profile change. It cannot be inferred from the current
fixtures, references, EOF, request metadata, or compatibility adapters.

### Alternatives considered

- **Infer `response_id` from the outbound request ID or temporary mode:**
  rejected because neither is an upstream response identifier and it would
  poison continuation metadata.
- **Use the empty `rid` variable or downstream generated IDs in the reference
  projects:** rejected because they are not extraction evidence.
- **Map an unreviewed nearby array offset:** rejected because fixture and
  direct-code evidence are absent.
- **Claim a synthetic `stop` finish reason at EOF:** rejected because EOF only
  proves transport completion, not the upstream terminal semantic.
- **Remove or rewrite the existing canonical fields immediately:** rejected
  because the approved change is limited to optional absence and does not
  remove the canonical fields.

### Reason no private index was invented

GWR-ARCH-001 and the repository invariants require every private payload index
to be named in `internal/geminiweb/protocol` and backed by a sanitized fixture
or direct source. Neither evidence source establishes an upstream response-ID
or finish-reason position. Inventing one would violate that rule, create a
false continuation state, and conceal a protocol change. The owner has now
approved the no-invention contract clarification as
`APPROVED_WITH_CONSTRAINTS`; the implementation and required regression tests
passed, so F-003 is `RESOLVED` under this no-invention contract.

## Temporary client credential handoff

### Owner approval

The owner approved a temporary local testing flow in which the client provides
Gemini cookie material through a dedicated admin-authenticated handoff. This
does not add cookie, credential, or session fields to `domain.GenerateRequest`.

### Approved boundary

- feature is disabled by default and requires `temporary_client.enabled` plus
  a configured dedicated account and loopback listener;
- `POST /internal/v1/admin/accounts/{id}/temporary-credential` accepts the
  temporary credential body and is protected by the admin service token;
- only `internal/geminiweb` parses and materializes the credential;
- runtime publishes an in-memory account snapshot with a bounded TTL and uses
  the existing `GeminiWebReverseProvider` for bootstrap, models, generate, and
  stream;
- `DELETE` clears the overlay and restores the configured source file when
  available; no cookie value is persisted, echoed, logged, metered, traced, or
  placed in a query string;
- no new provider, official API, browser automation, or fallback path is
  introduced.

This approved exception supersedes the earlier operator-only handoff wording
for the explicitly enabled local temporary-client feature. The normal backend
inference contract remains credential-free.
