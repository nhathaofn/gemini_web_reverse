# Operations

Gemini Web Runtime has one production inference path:

~~~text
internal backend → canonical runtime API → runtime.Service
→ GeminiWebReverseProvider → Gemini Web reverse HTTP protocol
~~~

It does not support an official Gemini API, Vertex AI, browser automation, a
provider selector, or an inference fallback. This runbook applies only to
operator-provisioned Gemini Web reverse accounts.

## Provision an account

Create an account entry with a stable non-secret ID, enabled: true, a
credential-file path, and an optional numeric auth_user. Mount the credential
file from the operator's secret system with the narrowest filesystem
permissions supported by the host. The runtime reads it into an immutable
in-memory snapshot; an in-flight request retains the snapshot it started with.

Do not place cookies, SAPISID values, XSRF values, session tokens, build labels,
or full request bodies in configuration, ticket comments, shell history, logs,
metrics, traces, or fixtures. They are never accepted from a canonical
inference request or a browser session.

Provision inference and administration service tokens separately from Gemini
Web account credentials. Both are loaded from files and stored only as one-way
digests in process memory. Send the appropriate token only in the
Authorization: Bearer header; query-string token parameters are rejected.

For local temporary-client testing, enable `temporary_client` with a dedicated
configured account ID and loopback server. The client sends its cookie only to
the admin-authenticated `/internal/v1/admin/accounts/{id}/temporary-credential`
handoff. The runtime keeps the parsed credential in memory for the configured
TTL, never persists or echoes it, and uses the existing reverse provider path.
Use `DELETE` on the same route to clear it and restore the source file when
available. Do not enable this mode on a non-loopback listener.

Unauthenticated access is permitted only when all three conditions hold: the
environment is exactly development, the listener is a literal loopback IP
address, and auth.allow_unauthenticated_loopback is explicitly enabled. It is
not a production deployment option.

## Start and assess readiness

The command entrypoint accepts a configuration file, for example:

~~~text
go run ./cmd/runtime -config path/to/runtime.json
~~~

This document records the command only; no build or runtime verification was
performed before Phase 12. On start, each configured account loads its
operator-provisioned credential, performs the concrete Gemini Web bootstrap,
and publishes reverse-discovered models. A credential file alone does not make
an account ready.

Use only the fixed internal health routes:

- GET /internal/v1/health/live confirms the process route is available.
- GET /internal/v1/health/ready returns ready only when the active protocol
  profile is valid and at least one concretely bound reverse account is ready.
- GET /internal/v1/health/providers reports only engine=gemini_web_reverse and
  redacted account state.

The API has no metrics route. The process exposes only the fixed in-process
metric aggregate to trusted embedding or operations code; adding a public
scrape endpoint would be a contract change and requires approval.

## Account maintenance

Use the fixed, admin-authenticated maintenance routes only for an existing
account ID:

- POST /internal/v1/admin/accounts/{id}/refresh refreshes that account's Gemini
  Web session.
- POST /internal/v1/admin/accounts/{id}/reload-credentials atomically reloads
  the operator-provisioned credential snapshot and refreshes that same account.

These operations cannot create a provider, choose a different provider, or
switch inference engines. Automatic recovery may refresh, rotate, or cool down
the same Gemini Web account. Before a sticky conversation, selection may use
another eligible reverse account under the existing selection policy; after it
becomes sticky, it never crosses to another account or mechanism.

## Diagnose safely

Use the canonical error code, server-generated HTTP correlation ID, requested
model policy or exact ID, resolved model, account ID, profile name, and safe
latency or attempt information. Do not request or preserve payload captures as
a diagnostic shortcut.

| Symptom | Expected meaning | Safe operator response |
|---|---|---|
| HTTP 400 / invalid_request | Canonical request, options, tool envelope, or conversation state is invalid. | Correct the canonical request; do not add private reverse fields. |
| HTTP 401 or 403 at the internal boundary | Missing, malformed, or role-inappropriate service token. | Re-provision the matching service-token file; never transmit it in a query string. |
| upstream_forbidden / authentication_failed | The selected reverse account was rejected upstream. | Check the operator credential source and account state; use account-bound refresh or reload. No official fallback is permitted. |
| upstream_rate_limited / 503 | The selected account is cooling down or otherwise unavailable. | Respect cooldown and capacity; wait or use only another eligible reverse account before conversation stickiness. |
| upstream_protocol_changed or stream_decode_failed | The reviewed Gemini Web protocol/profile no longer parses safely. | Stop treating output as valid, preserve only safe error metadata, assess the reviewed profile and fixture, and roll back to the last known-good reviewed release if needed. |
| upload_failed / media_fetch_failed | The guarded upload or trusted-media path failed its safety checks. | Validate canonical inline data or trusted-media configuration; never bypass host, redirect, MIME, or size checks. |

## Logs and metrics

Structured runtime request logs use fixed safe fields: request_id, engine,
account_id, requested_model, resolved_model, protocol_profile, stream, status,
latency_ms, and upstream_attempts. Every runtime event and error reports
engine=gemini_web_reverse. Unknown or unsafe identifiers are reduced to a safe
marker rather than emitted verbatim.

Payload logging is never enabled, including in development. Logs, metrics, and
traces must not include prompts, canonical request or response bodies, raw
reverse records, cookies, authorization or service tokens, credential
snapshots, session values, build labels, tool arguments, or tool results.
Tracing is disabled until a reviewed exporter can prove the same boundary.

The stable metric vocabulary is:

~~~text
gwr_requests_total
gwr_request_duration_seconds
gwr_upstream_duration_seconds
gwr_stream_first_event_seconds
gwr_stream_first_text_seconds
gwr_active_requests
gwr_active_streams
gwr_account_health
gwr_account_cooldown_seconds
gwr_session_refresh_total
gwr_cookie_rotation_total
gwr_model_discovery_total
gwr_model_resolution_total
gwr_protocol_decode_errors_total
gwr_upstream_errors_total
gwr_upload_bytes_total
gwr_media_fetch_total
gwr_tool_parse_failures_total
gwr_forbidden_fallback_attempts_total
~~~

Metric labels are bounded and never include account, model, request, user, or
secret values. gwr_forbidden_fallback_attempts_total remains zero because no
fallback code exists; any non-zero future implementation would be a regression
requiring investigation.

## Rollback and incident handling

For a protocol, deployment, or credential incident, stop or roll back to the
last reviewed runtime release and its reviewed configuration. Restore only
operator-controlled credential and service-token sources; do not copy prior
secret snapshots into a manifest, environment dump, or ticket. Reassess
readiness after the account bootstrap succeeds.

Do not mitigate an outage by enabling a public debug endpoint, browser-based
cookie acquisition, an official Gemini or Vertex API, another AI provider, or
a fallback router. Those actions violate the runtime architecture rather than
recovering this service.

Network-policy enforcement and container rollout procedures are completed in
Phase 11. The definitive verification record is produced in Phase 12; tests and
builds have not been run in Phases 2 through 10.
