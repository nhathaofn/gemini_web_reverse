# Model and Protocol Notes

## Phase 3 protocol baseline

The active protocol profile is `gemini_web_reverse_v1`, with fixture version
`gemini-web-reverse-v1-fixtures`. It owns reviewed Gemini Web bootstrap field
names, the generate RPC path, form/query names, request/response record
positions, and known generated-media positions. See `docs/PROTOCOL-PROFILES.md`.

Dynamic bootstrap discovery remains the source for build label, session data,
language, and account-scoped model records. No static build label, model ID,
first cached model, or HTML ordering is routing truth. The profile template
leaves model/request/session-dependent slots empty.

## Safety constraints

- A profile parser failure becomes `upstream_protocol_changed`; it is not
  repaired from unverified response data.
- The production profile is fixed through `protocol.Current()`; it has no
  registry, network downloader, or runtime selection path.
- Private protocol data stays in `internal/geminiweb`; canonical DTOs do not
  contain cookie, XSRF, build, session, RPC, or private-array details.
- Stream output in Phase 6 must derive from upstream records and cumulative
  state, never from a non-stream response or synthetic text chunks.

## Unresolved response semantics evidence

No reviewed fixture, profile fact, or direct reference parser establishes the
private upstream positions for a response identifier or terminal finish reason.
The state layer may preserve either fact only if a future reviewed decoder
supplies it; it does not create one. The owner approved CP-002/PP-001 with
constraints, so F-003 is resolved at the canonical contract boundary as
optional/omit-only without adding a private index.

## Phase 5 request/response boundary

The non-stream builder receives an exact account-scoped model from the
resolver and dynamic reverse-session fields from the selected account. It
does not choose a default model, copy a static build label, or accept a cookie
from the canonical request. Continuation values are accepted only when their
account/model/profile values remain sticky.

The non-stream decoder accepts only reviewed anti-XSSI/record/`wrb.fr` forms.
It returns `upstream_protocol_changed` for malformed private shapes and keeps
raw records, private payloads, and response samples out of errors and logs.
Generated-media values remain internal metadata until Phase 7 validates them.

## Phase 6 streaming boundary

The stream decoder reuses the reviewed `wrb.fr` record shape from the active
profile while incrementally framing upstream bytes. It retains cumulative
text, thought, and media prefixes across an allowed same-account retry, and
fails rather than merging divergent output. The provider measures the first
reviewed upstream record without emitting a timer-derived event.

## Phase 7 upload and media boundary

Canonical `inline_data` is not embedded into the Gemini Web generate payload.
The selected account first verifies base64/MIME/limits and sends the complete
bytes through fixed `content-push.googleapis.com`; only its returned file
reference enters the profile-owned attachment tuple. There is no remote URL
input in the canonical contract, and configuration cannot silently enable it.

Generated media is accepted only from the decoder's structured media slot.
Every initial URL and redirect hop must be exact trusted HTTPS media host
before credential-bearing request construction. Fetched bytes are bounded and
MIME-checked, then exposed as canonical base64 with source and actual size;
the original private URL remains inside `geminiweb`.

## Phase 8 and Phase 9 boundaries

CP-001 is approved only for optional `tools[]`, and Phase 8 is
`verified`: request-local declaration validation/nonce/prompt
and strict real-stream parsing stay entirely around the existing reverse core.
No native tool protocol, execution, raw JSON fallback, or provider change was
introduced.

Phase 9 readiness reads only the active profile's boolean validation through
`geminiweb` plus redacted account state. It does not disclose profile fields,
build/session data, or private protocol positions.

## Phase 10 observability boundary

Phase 10 is verified. Observability records only safe
correlation/operational facts around the existing path. Its stream-first-event
measurement comes from the concrete provider's first upstream record latency;
stream-first-text is recorded only after a real mapped text delta. Neither
measurement changes profile parsing, stream state, output, account selection,
or provider behavior.

## Phase 11 deployment boundary

Phase 11 packages the same runtime without changing model resolution or the
private profile. Its egress policy names only the host facts already owned by
the reverse transport, account support, content-push upload, and trusted-media
host rules. It cannot add a build label, static model, wildcard reverse host,
provider, credential delivery channel, ingress route, or diagnostic endpoint.

## Next phase

Phase 12 verifies the existing dynamic-model/profile and reverse-only rules;
it does not create protocol facts from a release build or live response.
