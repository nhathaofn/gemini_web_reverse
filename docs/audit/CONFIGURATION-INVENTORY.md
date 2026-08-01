# Configuration Inventory

Date: 2026-07-31  
Finding: F-005  
Scope: every field loaded by `internal/config.Config`.

`Loaded` means strict `DecodeJSON` overlays `Default()` and rejects unknown or
forbidden keys. `GWR-ARCH §35` is the minimal configuration source of truth;
the additional bounded tool-limit fields are internal safety extensions and
are explicitly documented by this inventory. Every entry either affects the
one reverse runtime path or fails closed. There are no accepted no-op keys.

| Key | Documented | Loaded | Validated | Used | Tested | Decision |
|---|---|---|---|---|---|---|
| `runtime.engine` | GWR-ARCH §35 | DecodeJSON | must be fixed engine | reverse-only guard | config/app tests | fixed sole engine |
| `runtime.environment` | GWR-ARCH §35 | DecodeJSON | development/production/test | auth, logger, traceback safety | config/logger/auth tests | bounded operating mode |
| `runtime.instance_id` | GWR-ARCH §35 | DecodeJSON | safe identifier | fixed structured-log field | config/logger/module tests | safe operational label |
| `server.host` | GWR-ARCH §35 | DecodeJSON | non-empty | listener/auth loopback binding | server/config/app tests | delivery bind |
| `server.port` | GWR-ARCH §35 | DecodeJSON | 1..65535 | listener address | server/config/app tests | delivery bind |
| `server.read_timeout` | GWR-ARCH §35 | DecodeJSON | positive | `http.Server` | server/config tests | delivery timeout |
| `server.write_timeout` | GWR-ARCH §35 | DecodeJSON | non-negative | `http.Server` | server/config tests | zero permitted for SSE |
| `server.idle_timeout` | GWR-ARCH §35 | DecodeJSON | positive | `http.Server` | server/config tests | delivery timeout |
| `server.max_body_bytes` | GWR-ARCH §35 | DecodeJSON | positive | route/server body bounds | server/routes/config tests | input bound |
| `auth.inference_token_file` | GWR-ARCH §35 | DecodeJSON | token loader at server composition | inference authorization | auth/module tests | mounted secret path |
| `auth.admin_token_file` | GWR-ARCH §35 | DecodeJSON | token loader at server composition | admin authorization | auth/module tests | separate mounted secret path |
| `auth.allow_unauthenticated_loopback` | GWR-ARCH §35 | DecodeJSON | exact development + loopback only | authorizer mode | config/auth tests | fail closed elsewhere |
| `reverse.protocol_profile` | GWR-ARCH §35 | DecodeJSON | only `auto` accepted | validates fixed current profile | config/profile tests | no profile registry/selector |
| `reverse.build_label_override` | GWR-ARCH §35 | DecodeJSON | bounded/control-free | private session snapshot | config/session/app tests | emergency override, warning without value |
| `reverse.bootstrap_timeout` | GWR-ARCH §35 | DecodeJSON | non-negative | account client bootstrap | config/client tests | account-local timeout |
| `reverse.request_timeout` | GWR-ARCH §35 | DecodeJSON | non-negative | fixed reverse transport | config/transport tests | account-local timeout |
| `reverse.stream_idle_timeout` | GWR-ARCH §35 | DecodeJSON | non-negative | concrete stream provider | config/provider-stream tests | upstream idle bound |
| `reverse.refresh_before_expiry` | GWR-ARCH §35 | DecodeJSON | non-negative; session manager bounds it | session refresh loop | config/session tests | reverse-session lifecycle |
| `reverse.model_registry_ttl` | GWR-ARCH §35 | DecodeJSON | non-negative | dynamic model registry | config/registry tests | LKG registry lifetime |
| `accounts[].id` | GWR-ARCH §35 | DecodeJSON | nonempty/unique | pool/provider binding | config/pool/module tests | stable non-secret identity |
| `accounts[].enabled` | GWR-ARCH §35 | DecodeJSON | typed boolean | composition includes enabled accounts only | config/module tests | disables whole account binding |
| `accounts[].credential_file` | GWR-ARCH §35 | DecodeJSON | required when enabled; store validates file | immutable credential store | config/credential/module tests | operator secret source only |
| `accounts[].auth_user` | GWR-ARCH §35 | DecodeJSON | decimal only | reverse path/header | config/bootstrap/transport tests | account-owned selector |
| `accounts[].proxy` | GWR-ARCH §35 | DecodeJSON | HTTP(S) URL only | account reverse transport | config/transport tests | explicit proxy only |
| `accounts[].max_concurrency` | GWR-ARCH §35 | DecodeJSON | non-negative | account limiter | config/limiter/pool tests | reverse capacity bound |
| `routing.default_policy` | GWR-ARCH §35 | DecodeJSON | known alias | resolver for `policy:auto` only | config/resolver tests | no effect on exact/explicit policy |
| `routing.strict_exact_model` | GWR-ARCH §35 | DecodeJSON | false rejected | startup invariant | config/runtime tests | exact fallback forbidden |
| `routing.refresh_on_model_miss` | GWR-ARCH §35 | DecodeJSON | false rejected | startup invariant | config/resolver tests | one refresh on exact miss required |
| `routing.allow_cross_account_retry_before_stream` | GWR-ARCH §35 | DecodeJSON | typed boolean | one bounded non-stream retry | config/runtime tests | reverse account only; no sticky retry |
| `streaming.heartbeat_interval` | GWR-ARCH §35 | DecodeJSON | non-negative | SSE route heartbeat | config/routes/stream tests | delivery-only heartbeat |
| `streaming.flush_each_event` | GWR-ARCH §35 | DecodeJSON | false rejected | startup invariant | config/SSE tests | canonical event flush required |
| `uploads.max_files` | GWR-ARCH §35 | DecodeJSON | positive | upload limits | config/upload tests | bounded reverse upload |
| `uploads.max_file_bytes` | GWR-ARCH §35 | DecodeJSON | positive | upload limits | config/upload tests | bounded reverse upload |
| `uploads.max_total_bytes` | GWR-ARCH §35 | DecodeJSON | positive and >= per-file | upload limits | config/upload tests | aggregate input bound |
| `uploads.allow_remote_url` | GWR-ARCH §35 | DecodeJSON | true rejected | startup invariant | config/security tests | no arbitrary fetch path |
| `tools.emulation_enabled` | GWR-ARCH §35 | DecodeJSON | typed boolean | request-plan enablement | tool/runtime tests | disabled by default |
| `tools.require_explicit_request_opt_in` | GWR-ARCH §35 | DecodeJSON | false rejected | tool-plan policy | config/tool tests | CP-001 opt-in required |
| `tools.strict_envelope` | GWR-ARCH §35 | DecodeJSON | false rejected | tool parser policy | config/tool/security tests | raw/fallback forms forbidden |
| `tools.max_declarations` | this inventory | DecodeJSON | positive | declaration validator | config/tool tests | bounded declaration count |
| `tools.max_description_bytes` | this inventory | DecodeJSON | positive | declaration validator | config/tool tests | bounded input |
| `tools.max_schema_bytes` | this inventory | DecodeJSON | positive | schema validator | config/tool/security tests | bounded input |
| `tools.max_schema_depth` | this inventory | DecodeJSON | positive | schema validator | config/tool/security tests | bounded nesting |
| `tools.max_calls` | this inventory | DecodeJSON | positive | envelope parser | config/tool tests | bounded output calls |
| `tools.max_envelope_bytes` | this inventory | DecodeJSON | positive | envelope parser | config/tool/security tests | bounded upstream parser buffer |
| `tools.max_arguments_bytes` | this inventory | DecodeJSON | positive | arguments validator | config/tool/security tests | bounded model output |
| `tools.max_arguments_depth` | this inventory | DecodeJSON | positive | arguments validator | config/tool/security tests | bounded model output nesting |
| `observability.log_level` | GWR-ARCH §35 | DecodeJSON | known level; debug only development | fixed logger | config/logger tests | safe filtering only |
| `observability.metrics_enabled` | GWR-ARCH §35 | DecodeJSON | typed boolean | optional in-process metrics | module/metrics tests | no metrics endpoint |
| `observability.tracing_enabled` | GWR-ARCH §35 | DecodeJSON | true rejected | startup invariant | config tests | no unreviewed exporter |
| `observability.log_payloads` | GWR-ARCH §35 | DecodeJSON | true rejected | startup invariant | config/logger tests | payload logging forbidden |

## Validation and usage evidence

- `internal/config/validate.go` owns configuration-level rejection and keeps
  values out of error text.
- `internal/app/module.go` is the only production composition root that turns
  accepted configuration into the fixed reverse client/session/resolver/service
  path.
- `internal/runtime/generate_test.go` proves the configured bounded
  cross-account retry remains reverse-only and retains an exact model.
- `internal/config/validate_test.go`, `internal/app/module_test.go`,
  `internal/geminiweb/session_test.go`, and `internal/observability/logger_test.go`
  cover defaults, fail-closed switches, build-label privacy, resolver defaults,
  and instance-ID wiring.
