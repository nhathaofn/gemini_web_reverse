# Canonical Option Support Matrix

Date: 2026-07-31  
Finding: F-002  
Status: `VERIFIED` by focused runtime, builder, resolver, and integration tests;
the final repository-wide command is recorded separately in the release
verification record.

The canonical contract is intentionally broader than the currently reviewed
private profile. A canonical field is never silently discarded. The runtime
performs profile preflight before account selection or model resolution, and
the concrete request builder repeats the check as a boundary defense.

| Canonical field / selector | Contract validation | Account selector / resolver behavior | Builder / concrete behavior | Decision and test evidence |
|---|---|---|---|---|
| `options.stream` | Required boolean; endpoint semantics are checked by `Service.Generate` and `ValidateStreamRequest`. | Not a model capability. | Dispatches to the true byte-stream provider path only when the stream endpoint is used; no non-stream emulation. | Supported. `TestServiceStreamRejectsNonStreamingRequestBeforeReverseCall`, integration stream/cancel tests. |
| `options.reasoning_effort` | Accepts a non-empty canonical string. | Would imply a reasoning requirement, but profile preflight runs first. | `ValidateGenerateOptionsForProfile` returns typed `invalid_request`; no private reasoning-effort value is guessed. | Unsupported by v1. Non-stream and stream early-rejection tests cover it. |
| `options.image_output` | Required boolean. | Would imply image-output capability, but profile preflight runs first. | Returns typed `invalid_request`; builder does not manufacture a private image-output flag. | Unsupported by v1. Non-stream and stream early-rejection tests cover it. |
| `options.temperature` | Domain enforces the canonical 0..2 range. | No selector/resolver path is entered after profile preflight. | Returns typed `invalid_request`; no nearby request-payload offset is reused. | Unsupported by v1. Non-stream and stream early-rejection tests cover it. |
| `options.max_output_tokens` | Domain requires a positive value. | No selector/resolver path is entered after profile preflight. | Returns typed `invalid_request`; no token-limit value is fabricated. | Unsupported by v1. Non-stream and stream early-rejection tests cover it. |
| `options.allow_emulated_tool` with approved `tools[]` | CP-001 opt-in and bounded declaration validation. | Not a native model capability; it stays a text-path policy. | Creates a request-local nonce plan, encodes it in the existing prompt, and strictly parses only actual upstream output. | Supported application-level emulation, no runtime execution. Integration tool/history test and security strict-envelope tests. |
| `model.mode=policy` (`auto`, `fast`, `balanced`, `thinking`, `image`, `research`) | Canonical alias validation. | Resolver selects only reverse-discovered eligible models; configured `default_policy` changes only `policy:auto`. | Builder receives the already resolved exact reverse model and does not reinterpret the alias. | Supported dynamic selection. Resolver default-policy and runtime policy tests. |
| `model.mode=exact` | Canonical exact ID validation. | Resolves exactly or returns `model_not_available`, refreshing only the selected account once. | Builder receives exactly that resolved ID; no alias or fallback replacement. | Exact semantics preserved even for the bounded pre-output reverse-account retry. `TestServiceExactModelMissDoesNotCallOrSubstituteReverseModel` and `TestServiceRetriesOneEligibleReverseAccountBeforeNonStreamOutputWithoutChangingExactModel`. |

## Preflight order

```text
canonical DTO validation
  -> profile option preflight (typed invalid_request if unsupported)
  -> tool-plan validation
  -> account selection
  -> dynamic model resolution
  -> concrete GeminiWebReverseProvider
  -> profile-owned request builder (defense-in-depth option check)
```

This order is implemented in `internal/runtime/generate.go` and
`internal/runtime/stream.go`. It prevents a selector/builder contradiction in
the production path: an unsupported canonical option cannot affect account
selection, resolved model choice, or a reverse request.

## Evidence

- `internal/runtime/generate_test.go`:
  `TestServiceRejectsUnmappedOptionsBeforeAccountAndModelSelection` and
  `TestServicePolicyCapabilitySelectorsReachReverseBuilderWithoutUnsupportedOptions`.
- `internal/runtime/stream_test.go`:
  `TestServiceStreamRejectsUnmappedOptionsBeforeAccountSelection`.
- `internal/geminiweb/request_builder_test.go`: builder-level typed rejection.
- `internal/models/resolver_test.go`:
  default-policy behavior and exact-selector preservation.
- `tests/integration/runtime_integration_test.go`: route-to-concrete-provider
  composition, exact model identity, true stream, cancellation, upload, and
  tool-history behavior using sanitized transport fixtures only.
