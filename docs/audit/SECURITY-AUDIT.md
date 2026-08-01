# Security Audit

| Area | Assessment | Evidence | Status | Severity |
|---|---|---|---|---|
| Credential isolation | opaque values/redacted String methods | `internal/geminiweb/credential.go:24-85` | EXACT_MATCH | INFORMATIONAL |
| Atomic reload | atomic snapshot and compare/check sequence | `internal/geminiweb/cookie_store.go:81-116,169-204` | EXACT_MATCH | INFORMATIONAL |
| Credential permissions | POSIX 0600/0700; Windows deployment ACL caveat | `internal/geminiweb/cookie_store.go:207-226` | ALLOWED_IMPLEMENTATION_DETAIL | LOW |
| Cookie/authorization transport boundary | only reverse builder applies them | `internal/geminiweb/transport.go:189-213` | EXACT_MATCH | INFORMATIONAL |
| Canonical metadata | normalized credential-like marker reject | `internal/domain/request.go:132-160`; `request_test.go:113-142` | VERIFIED (F-001 corrected) | INFORMATIONAL |
| Service auth | separate digest tokens/constant-time checks | `internal/security/service_token.go:13-101`; `internal/api/internal/auth.go:54-100` | EXACT_MATCH | INFORMATIONAL |
| Body/upload limits | bounded API/read and MIME/size validation | `internal/api/internal/generate.go:15-29`; `internal/geminiweb/upload.go:91-202` | EXACT_MATCH | INFORMATIONAL |
| Media SSRF/redirect | trusted validation before each authenticated fetch | `internal/geminiweb/media.go:103-202` | EXACT_MATCH | INFORMATIONAL |
| Filename trust | safe bounded presentation label required | `internal/domain/content.go:111-123,156-172` | VERIFIED (F-004 corrected) | INFORMATIONAL |
| Observability redaction | structured safe identifiers/no payload logging | `internal/observability/logger.go`; `metrics.go:42-82` | EXACT_MATCH | INFORMATIONAL |
| Runtime shell/tool execution | no shell executor or tool executor in production | static source scan | EXACT_MATCH | INFORMATIONAL |
| Git-history secret scan | no `.git` metadata in workspace | history unavailable | UNVERIFIED | INFORMATIONAL |

No credential value, prompt, raw upstream body, or fixture secret is reproduced
in this audit. The history scan limitation is reported rather than inferred.

The new `tests/security` suite passed and covers service/admin token separation,
constant-time matching, credential-like metadata rejection, redaction,
body/upload limits, media SSRF/redirect and trusted-host policy, forbidden
official hosts, strict tool nonce/schema/size/depth/unknown-tool failures, no
runtime tool execution, and default-off CORS. No secret value, prompt, raw
upstream body, or credential material is reproduced here.
