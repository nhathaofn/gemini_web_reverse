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

Status: `DRAFT — BLOCKED_PENDING_DECISION` (2026-07-31). This proposal does
not approve an API, DTO, event, or protocol change.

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

### Proposed behavior

Until a decision is approved, retain the current fail-closed behavior:

- emit only response facts demonstrated by the active reviewed profile and
  sanitized fixtures;
- leave `response_id` and `finish_reason` absent when the upstream evidence
  does not establish them;
- do not derive either value from request IDs, temporary IDs, timestamps,
  generated UUIDs, text markers, or a compatibility adapter.

To unblock implementation, the owner must choose one of the following:

1. provide a sanitized representative non-stream and stream fixture (or
   direct reviewed source) that proves the exact response positions and their
   semantics; then add named profile constants, decoder/state tests, and
   continuation tests; or
2. approve a contract clarification that explicitly defines these fields as
   unavailable/unknown for the reviewed profile, with the exact canonical
   behavior and compatibility wording recorded before any contract edit.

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
  because the contract is locked and no approval has been granted.

### Reason no private index was invented

GWR-ARCH-001 and the repository invariants require every private payload index
to be named in `internal/geminiweb/protocol` and backed by a sanitized fixture
or direct source. Neither evidence source establishes an upstream response-ID
or finish-reason position. Inventing one would violate that rule, create a
false continuation state, and conceal a protocol change. F-003 therefore
remains `BLOCKED_PENDING_DECISION` without blocking the independent audit,
test, build, and deployment work.
