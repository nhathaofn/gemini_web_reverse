# F-003 Protocol Decision

Date: 2026-07-31

## Scope

This decision records the complete repository evidence review and the owner's
contract decision for the two canonical values named by F-003. The approved
change clarifies optional absence only; it does not change the route set,
protocol profile, provider wiring, or inference architecture.

## Evidence matrix

| Field | Candidate source | Fixture evidence | Stable across samples | Repo evidence | Safe to implement |
|---|---|---|---|---|---|
| `response_id` | A response-level private field is not established. The reviewed payload proves conversation and candidate-choice positions; the request continuation tuple's response slot is outbound state, not evidence of an incoming response field. | `fixtures/response/non_stream_complete.txt:3` and `fixtures/stream/split_records.txt:2-4` contain reviewed conversation/choice records with no response identifier. Malformed samples do not add one: `fixtures/response/malformed_record.txt:3`, `fixtures/stream/malformed_record.txt:2`. | No. The same absence is observed in the reviewed non-stream and stream samples; no representative sample contains a response identifier whose semantics can be compared. | Local decoder extracts only conversation at `internal/geminiweb/response_decoder.go:170-177` and choice at `internal/geminiweb/response_decoder.go:178-191`; the profile's response-continuation slot is only `internal/geminiweb/protocol/fields.go:77-80`. The direct Go reference initializes `rid` without extracting it at `references/gemini-web-to-api/internal/modules/providers/gemini_service.go:950-968`; its continuation tuple is outbound at `references/gemini-web-to-api/internal/modules/providers/gemini_chat_session.go:135-144`. | **No.** Do not add a private response index, request ID alias, timestamp/UUID, or compatibility-generated value. |
| `finish_reason` | No reviewed private terminal-reason field is identified. Transport EOF and the canonical terminal event type prove completion of the runtime path, not an upstream finish semantic. | `fixtures/response/non_stream_complete.txt:3` and `fixtures/stream/split_records.txt:2-4` contain no finish-reason field. The malformed samples are only parser-failure cases: `fixtures/response/malformed_record.txt:3`, `fixtures/stream/malformed_record.txt:2`. | No. No reviewed non-stream or stream sample contains a terminal reason, so stability and semantics cannot be established. | Local response parsing has no finish-reason extraction at `internal/geminiweb/response_decoder.go:147-192`; stream state only preserves a nonempty decoder-supplied value at `internal/geminiweb/stream_state.go:129-147`, and the runtime maps it without fabrication at `internal/runtime/stream.go:180-184`. The Python reference emits cumulative text and returns at EOF at `references/gemini-web2api/gemini_web2api/gemini.py:225-270`; its outer compatibility server fabricates `stop` at `references/gemini-web2api/gemini_web2api.py:564-573`, which is not upstream evidence. | **No.** Do not hardcode `stop`, infer a reason from EOF, or inherit an outer compatibility adapter's value. |

## Decision

**Evidence result: Case B — no safe upstream field implementation.**

This is Case B from the release procedure. The evidence sweep found no safe
direct private-protocol source for either field. No protocol index, synthetic
identifier, timestamp, request-ID alias, or finish reason was added. The
canonical terminal invariant remains event-type based: `response.completed` or
`response.failed`, as defined by `api/internal-v1.openapi.yaml:950-1018` and
`internal/domain/event.go:5-33`.

## Contract proposal status

`docs/workbench/CONTRACT-CHANGE-PROPOSALS.md` Proposal CP-002 / PP-001 is now
`APPROVED_WITH_CONSTRAINTS` by the owner. The approved clarification is:

```text
response_id: optional
finish_reason: optional
```

Missing values are omitted under the existing `omitempty` convention. No
`null`, empty string, `unknown`, request ID, timestamp, generated UUID, or
EOF-derived terminal reason may be emitted. A value is allowed only when a
future reviewed decoder source proves it; no new private index is introduced
in this session. Backend callers must tolerate omission, and terminality is
still determined by event type.

## Implementation status

The approved implementation is limited to canonical DTO/schema documentation,
strict optional-field contract tests, and mapper/stream regression tests. The
existing decoder and stream state remain fail-closed: they do not extract an
unproven response position, and they preserve a nonempty value only if a
verified decoder result supplies one at
`internal/geminiweb/stream_state.go:129-147`. The required regression and
build commands passed in this continuation. The contract decision is
therefore applied and F-003 is resolved without invented protocol data.

## Release consequence

The owner approval removes the contract-decision blocker without supplying
protocol evidence. The regression and build gates passed under the
optional-absence contract. Image, digest, deployment, egress, and live-smoke
gates remain independently environment-gated.

## Final F-003 status

```text
F-003: RESOLVED
Decision: APPROVED_WITH_CONSTRAINTS
response_id: optional; omit when no verified upstream value exists
finish_reason: optional; omit when no verified upstream value exists
Fake response ID: absent
Default stop reason: absent
```

Evidence: `internal/domain/optional_fields_test.go:9-124`,
`internal/runtime/generate_test.go:50-94`,
`internal/runtime/stream_test.go:13-52`,
`tests/contract/schema_test.go:164-190`, and the passing commands recorded in
`docs/audit/PRODUCTION-READINESS.md`.
