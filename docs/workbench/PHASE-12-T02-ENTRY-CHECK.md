# Phase 12 P12-T02 Entry Check

Date: 2026-07-31

Status: blocked

## Requirements and scope

Requirements: Phase 12 live smoke suite: operator-owned credential bootstrap,
model list, text, stream, conversation, upload, media, refresh, reload, and
cancel.

The suite must run only against the deployed concrete Gemini Web reverse
runtime using credentials mounted by the operator. Its evidence must contain
only safe pass/fail metadata, never cookies, request bodies, prompts, raw
upstream records, private URLs, or generated sensitive content.

`ALLOW_LIVE_SMOKE` is not `true`, so no operator-owned credential mount or
approved live target may be used. `LIVE_SMOKE_GATE: NOT_AUTHORIZED`. The task
is blocked rather than substituting an official API, browser flow, fake live
response, or public credential.
