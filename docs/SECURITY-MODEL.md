# Security model

## Fixed trust boundary

The runtime has exactly one engine and one production inference path:

~~~text
Backend → Canonical Runtime API → GeminiWebReverseProvider
→ Gemini Web private reverse HTTP protocol → canonical response/event
~~~

engine=gemini_web_reverse is fixed in canonical responses, canonical stream
events, errors, health facts, and structured operational records. Configuration
cannot select an alternate engine, a provider plugin, an official Gemini API,
Vertex AI, browser automation, or an SDK fallback.

Only internal/geminiweb knows private Gemini Web protocol hosts, bootstrap
fields, cookies, session values, anti-XSSI framing, private payload positions,
and upload/media protocol details. domain does not import that package, and the
internal API receives only canonical DTOs and runtime.Service.

## Credentials and sessions

Normal Gemini Web credential material is operator-provisioned only. It is loaded
from account-owned files into immutable snapshots. The explicitly enabled local
temporary-client exception is described below; no other user, browser,
canonical-request, query-string, or API-body path is accepted. Snapshot values
are private to internal/geminiweb; they do not serialize to canonical DTOs,
errors, logs, metrics, traces, fixtures, or source control.

Credential reload publishes a replacement snapshot atomically. Existing work
continues with the snapshot it already holds, and future work sees the new
snapshot. In-memory supporting-cookie rotation remains account-local and never
writes the operator's source file.

An explicitly enabled loopback temporary-client mode is the sole user-input
exception for local testing. Its admin-authenticated handoff accepts a raw
cookie only for the configured temporary account, publishes an in-memory
snapshot with a bounded TTL, and never adds the value to a canonical DTO,
response, log, metric, trace, query string, or file. Clearing the handoff
reloads the configured source file or clears the snapshot when no source file
exists. This mode is disabled by default and requires a loopback server.

The internal listener uses separate inference and administrator bearer tokens.
Only one-way token digests are retained by the authorization boundary and
comparison is constant-time. Query-string token forms are rejected. The sole
unauthenticated mode is an explicit development listener on a literal loopback
IP address; it cannot be used in production.

## Canonical request and output controls

Inference DTOs contain no cookie, credential, authorization, session, build, or
provider-selection field. Credential-like metadata keys are rejected. Exact
model requests resolve exactly or return model_not_available; a policy alias
may be dynamically resolved only from current reverse discovery.

The reverse request builder accepts only profile-supported canonical options.
Tool emulation is opt-in, declaration-bound, nonce-bound, and strict-envelope
parsing without tool execution. Streaming derives deltas from actual upstream
cumulative records and terminates safely on malformed framing or a changed
prefix; it does not buffer a complete answer or fabricate output.

Inline input data is bounded and materialized through the selected account's
fixed Gemini Web content-push path. Generated media is accepted only after the
private decoder supplies a reviewed structured reference and the guarded fetch
validates host, redirect, MIME, and byte bounds. Canonical output contains safe
base64 data rather than a private reverse URL.

## Operational data minimization

The following headers and equivalent fields are redacted everywhere outside the
private transport boundary: Cookie, Authorization, X-Goog-AuthUser, XSRF, and
SAPISIDHASH values, plus service-token headers. Request/response bodies,
prompts, raw reverse data, credential/session values, tool arguments, and tool
results are not logging inputs.

Structured request records are restricted to fixed correlation and operating
facts: request ID, fixed engine, safe account/model/profile identifiers, stream
flag, outcome, latency, attempt count, and canonical error code. Identifier
values outside a short safe character set are replaced by invalid; this prevents
a caller-controlled identifier from becoming an arbitrary log value.

Metrics use a fixed vocabulary and bounded status/outcome labels. They do not
contain request IDs, account IDs, model IDs, user/PII fields, prompt/body data,
credentials, or raw protocol data. The metric aggregate is in-process only;
there is no public debug or metrics HTTP route. Tracing configuration fails
closed because no reviewed exporter exists.

Debug payload logging is unavailable in every environment. Debug log level is
allowed only in the exact development environment and still uses the same fixed
safe event shapes. Production crash dumps and debug endpoints are not part of
the runtime surface.

## Failure and recovery limits

Reverse failures can refresh, rotate, cool down, or select another eligible
Gemini Web reverse account before a conversation becomes sticky. They never
switch to a different inference mechanism. A sticky conversation stays tied to
its selected account. Failure responses expose a canonical error code and safe
message, never a raw upstream body or secret-bearing detail.

Protocol drift is a safety failure, not a compatibility opportunity: malformed
framing, unknown private fields, or unexpected cumulative-stream rewrites fail
closed as canonical reverse errors. Updating a protocol profile requires direct
source or fixture evidence and review; operational rollback uses a previously
reviewed runtime release rather than an unofficial fallback.

## Deployment boundary

Container hardening, credential mount details, and egress enforcement are
specified in Phase 11. Production egress must allow only necessary Gemini Web
reverse, upload, and trusted-media hosts and deny official Gemini/Vertex hosts
and other AI providers. A deployment must not weaken this boundary through a
proxy, browser, debug service, or unrestricted sidecar.

## Assurance status

This document reflects the code-reading implementation and the repository-local
verification completed in Phase 12. It is not a substitute for the remaining
external live-smoke, image, and cluster-enforcement evidence recorded in the
audit/release records.
