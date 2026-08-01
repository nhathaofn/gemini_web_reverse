# Backend Integration Contract

The backend calls only the private canonical Runtime API. The runtime has one
fixed engine, `gemini_web_reverse`, and owns Gemini Web credential/session
material. The normal backend inference path must never send a cookie, session,
token, provider selector, private protocol field, or direct Gemini request.
The explicitly enabled local temporary client is the only exception: it sends
cookie material to the separate admin handoff route, never to a canonical
inference route.

## Startup and authentication

1. Mount the JSON runtime configuration and the credential, inference-token,
   and admin-token files outside the image and read them as files.
2. Poll `GET /internal/v1/health/live` to confirm the process, then wait for
   `GET /internal/v1/health/ready` before sending inference traffic.
3. Send the inference service token as `Authorization: Bearer ...` for
	generate, stream, models, and cancel. Use the separate admin token only for
	account refresh/reload and explicitly enabled temporary-cookie handoff
	actions. Health routes are the only unauthenticated routes when the
	deployment policy allows it.

## Canonical requests

The backend creates a unique `request_id`, sends the canonical JSON request to
`POST /internal/v1/generate` or `/internal/v1/generate/stream`, and stores the
returned `conversation` state together with its full conversation history.
The next turn sends that state back unchanged; it does not construct private
IDs or choose a different account for a sticky conversation.

The response and every event report `engine=gemini_web_reverse`, requested and
resolved model facts, and only redacted account metadata. Exact model misses,
validation errors, authentication errors, and protocol changes are surfaced
as canonical error codes and must not be blindly retried.

## SSE, cancellation, and retry

Stream `data` frames contain canonical JSON events. Ignore `: heartbeat`
comments, require increasing `id`/`sequence`, expect `response.started` then
`model.resolved`, and stop after one `response.completed` or
`response.failed`. A backend/client disconnect must cancel its request context;
an explicit cancel uses `POST /internal/v1/requests/{request_id}/cancel`.
Do not retry after partial output unless the runtime has already preserved the
same upstream cumulative prefix. Backend retries are limited to pre-output
transport failures under the backend's idempotency policy.

## Operations and secrets

For local testing only, `POST /internal/v1/admin/accounts/{id}/temporary-credential`
accepts the client cookie for the configured temporary account. The response
contains only account/status/engine metadata. The matching `DELETE` clears the
overlay; the runtime never persists, logs, or returns the cookie.

`/internal/v1/models` and `/internal/v1/accounts` contain only reverse-derived
model and health summaries. Runtime logs/errors/metrics must not receive
prompts, bodies, cookies, session values, tool arguments, or raw upstream
responses. The backend remains responsible for user auth, quotas, history,
moderation, and tool execution; runtime tool emulation is an opt-in prompt
parser and never executes tools.
