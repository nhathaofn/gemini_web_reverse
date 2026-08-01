# Protocol profiles

## Current profile

Production uses exactly one reviewed profile:

```text
gemini_web_reverse_v1
fixture set: gemini-web-reverse-v1-fixtures
```

Its implementation is confined to `internal/geminiweb/protocol`. It owns
private Gemini Web RPC paths, form/query names, bootstrap field names, record
framing positions, request payload positions, and known generated-media
positions. Canonical API DTOs must never contain these facts.

## Evidence and exclusions

The v1 facts were cross-checked against direct implementation code in:

- Go `internal/modules/providers/gemini_service.go` (`EndpointGenerate`,
  `buildGenerateInner`, response parsing);
- Python `gemini_web2api/gemini.py` (`_build_payload`, `_get_url`, and
  `wrb.fr` record handling).

Neither source is copied wholesale. In particular, v1 excludes static build
labels, static/default model selection, the Python non-streaming streaming
fallback, sleep-based retry, source logging of upstream response bodies, and
any automatic repair inferred from changed upstream data.

Phase 5 adds profile-owned request conversion for canonical text/file and
conversation values, plus strict `wrb.fr` response decoding. The profile does
not silently map canonical reasoning, temperature, output-token, or
image-output options because the reviewed direct-source evidence does not
establish stable v1 values for them. Such requests fail explicitly until a
new versioned profile fixture proves a mapping.

Phase 6 uses the same reviewed outer/inner `wrb.fr` record facts incrementally
from response bytes. It does not invent a separate stream profile or use a
completed non-stream body as a source of deltas.

## Change procedure

1. Capture and sanitize a new fixture with no credentials, tokens, cookies,
   account identifiers, or user content.
2. Identify each changed private field or position from direct upstream
   evidence.
3. Add named constants and a new profile version; do not edit a profile based
   on an unverified production failure.
4. Keep the previous fixture set and run its regression coverage in Phase 12.
5. Update `docs/workbench/SOURCE-MAP.md`, `FILE-MAP.md`, and
   `MODEL-AND-PROTOCOL-NOTES.md` before activating the new reviewed profile.

There is no runtime profile registry, network-downloaded profile, or fallback
profile. If the active profile cannot parse an upstream response, the runtime
returns `upstream_protocol_changed`.
