# Gemini Web Runtime — Working Invariants

## Source of truth

Resolve design questions in this order:

1. `TAI-LIEU-KIEN-TRUC-GEMINI-WEB-RUNTIME.md` (`GWR-ARCH-001`)
2. `PLAN-AI-TRIEN-KHAI-GEMINI-WEB-RUNTIME.md` (`GWR-PLAN-001`)
3. Existing canonical contract, code, configuration, and tests in this repository
4. Direct source code, configuration, and tests in `references/gemini-web-to-api`
5. Direct source code, configuration, and tests in `references/gemini-web2api`
6. Explicitly documented engineering judgement

README files are not technical source material. Never infer a private-protocol
field index, endpoint, or response shape without a direct-code or sanitized-
fixture source.

## Fixed architecture

There is exactly one inference engine and one production path:

```text
Backend → Canonical Runtime API → GeminiWebReverseProvider
→ Gemini Web private protocol → canonical response/event
```

Production wiring may contain only `GeminiWebReverseProvider`. A private
interface is allowed only for tests, transport injection, or protocol profiles;
it must not become a provider factory, plugin registry, router, or fallback
mechanism.

## REV invariants

- `REV-001`: all inference uses Gemini Web private reverse HTTP protocol only.
- `REV-002`: operator-provisioned Gemini Web cookie/session material is the
  credential source; never acquire it from a user or browser.
- `REV-003`: reverse errors may retry, refresh, rotate, cooldown, or switch to
  another eligible reverse account before a sticky conversation; they never use
  an alternate inference mechanism.
- `REV-004`: any anonymous path still uses Gemini Web reverse protocol.
- `REV-005`: no browser automation, DOM interaction, Playwright, Selenium,
  Chromedp, or Chrome DevTools Protocol in runtime code or dependencies.
- `REV-006`: no open provider abstraction; production has one concrete reverse
  provider.
- `REV-007`: prohibited dependencies/imports must remain blocked by CI.
- `REV-008`: deployment egress is limited to required Gemini Web reverse,
  upload, and trusted media hosts; official endpoints are denied.
- `REV-009`: canonical API has no provider selector and always reports
  `engine=gemini_web_reverse`.
- `REV-010`: inference DTOs and metadata never accept cookie, credential,
  session, or authorization material.
- `REV-011`: an exact requested model either resolves exactly or returns
  `model_not_available`; policy aliases alone may select dynamically.
- `REV-012`: tests and CI prove the preceding invariants, including the real
  reverse transport path and secret redaction.

## Contract and package boundaries

- Do not change API routes, DTO fields, event types, error codes, or the
  canonical engine. Put any necessary proposal in
  `docs/workbench/CONTRACT-CHANGE-PROPOSALS.md`; do not apply it without
  approval.
- Only `internal/geminiweb` may know Gemini Web hosts, `wrb.fr`, anti-XSSI,
  cookies, build labels, session tokens, private payload indices, or upload
  protocol details.
- `internal/api/internal` talks only to domain DTOs and `runtime.Service`.
  It never constructs Gemini HTTP requests.
- `domain` never imports `geminiweb`.
- Private protocol indices belong to a named `protocol` constant/profile and
  need fixture-backed tests. Do not scatter magic indices.

## Streaming and model rules

- Streaming is actual upstream byte streaming: framing → anti-XSSI → `wrb.fr`
  → inner payload → cumulative state → delta → canonical event → flushed SSE.
  Never buffer a full response, split words/characters, sleep, or fabricate
  deltas.
- If the private stream cannot be parsed, emit the appropriate canonical error
  such as `upstream_protocol_changed`; do not simulate an answer.
- Never use a static `default_model`, a first cached/discovered model, or a
  static build label as a source of truth.

## Secret, media, and operations rules

- Do not put cookies, tokens, credential values, request bodies, prompts, or
  raw upstream bodies in logs, errors, metrics, traces, fixtures, tests, or Git.
- Credential reloads publish immutable snapshots atomically; an in-flight
  request retains its old snapshot.
- Do not trust file names, remote URLs, redirects, or lookalike media hosts.
  Never forward cookies to an untrusted redirect host.
- Runtime does not execute tools. Tool emulation is opt-in, strict-envelope
  parsing only.

## Delivery discipline

- Execute `GWR-PLAN-001` sequentially from Phase 2 through Phase 12.
- Before each task, record requirement IDs, direct source inheritance, owned
  files, implementation status, and tests in `docs/workbench/`.
- Write tests alongside implementation, but do not run tests or builds during
  Phases 2–11. Phase 12 is the first authorized verification phase.
- Before Phase 12, perform a code-reading integration audit for the complete
  internal route → service → account selector → model resolver → reverse
  provider → transport → builder → decoder → canonical-output path.
- Use only `not_started`, `in_progress`, `implemented_unverified`, `blocked`,
  and `verified` in workbench task state. Mark `verified` only after a test
  actually passes. Do not add TODO/FIXME, placeholders, no-ops, fake success,
  or unused production components.
