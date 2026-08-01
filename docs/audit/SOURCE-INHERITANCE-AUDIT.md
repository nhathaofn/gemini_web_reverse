# Source Inheritance Audit

Only direct source code and tests were used; reference README files were
excluded as technical authority.

| Concern | Direct source evidence | Local implementation / assessment |
|---|---|---|
| v1 request envelope and 69-slot payload | `references/gemini-web-to-api/internal/modules/providers/gemini_service.go:788-825` | Named local profile slots in `internal/geminiweb/protocol/fields.go:43-105`; safety rewrite is `EXACT_MATCH` |
| continuation request tuple | `references/gemini-web-to-api/internal/modules/providers/gemini_chat_session.go:135-144` | local profile builds the three-field tuple at `protocol/profile.go:163-171`; `EXACT_MATCH` |
| response conversation/choice extraction | reference parser `gemini_service.go:950-968` extracts CID/choice but leaves RID empty | local decoder mirrors only supported observed positions; F-003 applies the approved optional/omit-only contract, not a guessed index |
| upload form/reference | reference `gemini_upload.go:119-166` | local `upload.go:239-309` uses bounded/validated content-push implementation; `ALLOWED_IMPLEMENTATION_DETAIL` hardening |
| byte streaming/cumulative deltas | `references/gemini-web2api/gemini_web2api/gemini.py` direct stream logic | local `provider_stream.go` plus decoder/state provide safer true-stream implementation; `EXACT_MATCH` |
| reference unsafe behavior excluded | reference Python has static defaults/fallbacks/truncation/raw tool parsing | local code intentionally does not inherit them; `ALLOWED_IMPLEMENTATION_DETAIL` |

The reviewed sources contain no sanitized, unambiguous response-id or
finish-reason slot evidence suitable for `protocol/fields.go`. Per GWR-ARCH-001
and `AGENTS.md`, a new private index must not be inferred.

This exclusion is the recorded F-003 evidence boundary, not an omitted audit
step. The full source sweep includes both reference repositories, local
fixtures, protocol profiles, non-stream/stream decoders, cumulative state, and
conversation metadata; CP-002/PP-001 retains the owner decision point.
