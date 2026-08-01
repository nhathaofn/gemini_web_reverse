# PLAN CHO AI TRIỂN KHAI — GEMINI WEB RUNTIME

> **Mã tài liệu:** `GWR-PLAN-001`  
> **Phiên bản:** `1.0.0`  
> **Ngày lập:** `31/07/2026`  
> **Tài liệu kiến trúc bắt buộc:** [`TAI-LIEU-KIEN-TRUC-GEMINI-WEB-RUNTIME.md`](./TAI-LIEU-KIEN-TRUC-GEMINI-WEB-RUNTIME.md)  
> **Mục tiêu:** Hướng dẫn một coding AI triển khai dự án từ repository rỗng đến runtime production-ready.  
> **Nguyên tắc tuyệt đối:** Chỉ dùng Gemini Web reverse; không thay thế bằng bất kỳ hình thức inference nào khác.

---

## 0. Cách sử dụng file plan

Coding AI phải làm theo thứ tự phase. Không được nhảy qua exit gate.

Mỗi task có dạng:

```text
TASK-ID
Requirements
Nguồn kế thừa
Files
Công việc
Tests
Exit criteria
```

AI phải:

1. đọc toàn bộ `GWR-ARCH-001`;
2. tạo traceability checklist;
3. thực hiện từng task;
4. chạy test sau mỗi task;
5. không tự thêm provider;
6. không tự đổi API contract;
7. cập nhật `docs/IMPLEMENTATION-STATUS.md`;
8. dừng phase nếu reverse-only gate fail.

---

# PHẦN I — HỢP ĐỒNG LÀM VIỆC CỦA CODING AI

## 1. System prompt đề xuất cho coding AI

```text
Bạn đang triển khai Gemini Web Runtime theo hai tài liệu:
1. TAI-LIEU-KIEN-TRUC-GEMINI-WEB-RUNTIME.md
2. PLAN-AI-TRIEN-KHAI-GEMINI-WEB-RUNTIME.md

Gemini Web reverse là inference engine duy nhất và bắt buộc.

Bạn không được:
- thêm Gemini API chính thức;
- thêm Vertex AI;
- thêm Google Gen AI SDK;
- thêm OpenAI/Anthropic/local provider;
- thêm OAuth làm provider inference;
- thêm browser automation;
- thêm fallback provider;
- nhận cookie trong inference request;
- dùng simulated streaming;
- silent fallback model;
- thay canonical contract mà không cập nhật tài liệu và test.

Khi reverse lỗi, phải refresh/retry/rotate/cooldown hoặc trả lỗi.
Không được cứu request bằng cơ chế khác.

Mỗi thay đổi phải:
- tham chiếu requirement ID;
- giữ nguồn kế thừa rõ;
- có test;
- chạy reverse-only guard;
- không log secret.
```

## 2. Luật dừng bắt buộc

AI phải dừng và báo blocker nếu:

- private protocol không còn parse được và chưa có fixture mới;
- credential người vận hành không hợp lệ;
- task yêu cầu official API;
- task yêu cầu browser automation;
- task yêu cầu lấy cookie trái phép;
- test reverse-only fail;
- không xác định được nguồn field index;
- upstream response thay đổi nhưng chưa xác minh.

AI không được tự “giải quyết” bằng provider khác.

## 3. Thứ tự nguồn sự thật

1. `TAI-LIEU-KIEN-TRUC-GEMINI-WEB-RUNTIME.md`.
2. File plan này.
3. Code đã merge trong repo mới.
4. Mã nguồn hai repo tham khảo.
5. Fixture đã sanitize.
6. Phán đoán của AI.

Nếu mâu thuẫn, thứ tự trên thắng.

---

# PHẦN II — CHIẾN LƯỢC REPOSITORY

## 4. Repository mới

Tên đề xuất:

```text
gemini-web-runtime
```

Không fork công khai rồi giữ lịch sử lẫn lộn. Tạo repo rỗng để:

- kiểm soát phần port;
- gắn attribution rõ;
- bỏ public adapters;
- tránh dead code;
- áp reverse-only CI ngay từ đầu.

## 5. Branch strategy

```text
main
develop
feature/Pxx-task-name
fix/Pxx-task-name
```

Mỗi PR:

- tối đa một nhóm task liên quan;
- có requirement IDs;
- có source inheritance;
- có test;
- không chứa credential/fixture thô;
- reverse-only checks pass.

## 6. Commit convention

```text
feat(runtime): implement canonical generate service [API-001][REV-001]
feat(geminiweb): port dynamic bootstrap [SRC-GO-001][ACC-005]
test(reverse-only): reject official API dependencies [REV-007]
fix(stream): enforce partial retry prefix guard [STR-004]
docs(trace): update implementation status [SYS-001]
```

---

# PHẦN III — CẤU TRÚC TRACKING

## 7. File tracking AI phải duy trì

Tạo:

```text
docs/IMPLEMENTATION-STATUS.md
docs/SOURCE-INHERITANCE.md
docs/PROTOCOL-PROFILES.md
docs/SECURITY-MODEL.md
docs/OPERATIONS.md
docs/TEST-MATRIX.md
```

`IMPLEMENTATION-STATUS.md`:

```markdown
| Task | Status | Commit | Requirements | Tests | Notes |
|---|---|---|---|---|---|
| P00-T01 | done | abc123 | REV-001 | TestReverseOnlyEngine | |
```

`SOURCE-INHERITANCE.md`:

```markdown
| New file/function | Source repo/file | Port type | Changes |
|---|---|---|---|
| bootstrap.go | Go gemini_service.go | selective port | atomic snapshot |
```

---

# PHẦN IV — PHASE 0: KHÓA KIẾN TRÚC REVERSE-ONLY

## Mục tiêu

Tạo repo, CI và guardrails trước khi port logic.

## `P00-T01` — Khởi tạo Go module

**Requirements:** `ADR-001`, `REV-001`, `SYS-009`  
**Nguồn:** repo Go về Go version/module conventions  
**Files:**

```text
go.mod
cmd/runtime/main.go
internal/app/module.go
internal/config/config.go
Makefile
README.md
LICENSE
```

**Công việc:**

- tạo module;
- chọn Go version tương thích với dependency base;
- thêm server/lifecycle dependency tối thiểu;
- chưa thêm SDK AI;
- main chỉ load config và start skeleton.

**Tests:**

- `go test ./...`;
- binary build.

**Exit:**

- repo build sạch;
- không có provider dependency ngoài standard HTTP stack.

## `P00-T02` — Reverse-only config guard

**Requirements:** `REV-001`, `REV-006`, `REV-009`, `SYS-009`, `SYS-010`  
**Files:**

```text
internal/config/validate.go
internal/config/forbidden.go
internal/app/reverse_only_guard.go
internal/config/validate_test.go
```

**Công việc:**

- `runtime.engine` chỉ nhận `gemini_web_reverse`;
- reject forbidden config keys;
- startup log engine cố định;
- không có provider enum mở.

**Tests:**

- reject `official`;
- reject `vertex`;
- reject `openai`;
- reject official API key fields;
- accept reverse config.

## `P00-T03` — Forbidden dependency/host CI

**Requirements:** `REV-007`, `REV-008`, `SEC-009`, `TST-REV-001`, `TST-REV-002`  
**Files:**

```text
scripts/check-forbidden-deps.sh
scripts/check-forbidden-hosts.sh
.github/workflows/ci.yml
tests/reverse_only/
```

**Công việc:**

- scan `go.mod`, `.go`, YAML;
- deny SDK/browser libs;
- deny official API hosts;
- allow source docs to mention denylist nhưng script phải loại trừ docs nếu cần;
- chạy trong CI trước test.

**Exit gate Phase 0:**

```text
[ ] engine locked
[ ] forbidden config rejected
[ ] forbidden dependency scan pass
[ ] forbidden host scan pass
[ ] project builds
[ ] no inference path yet
```

---

# PHẦN V — PHASE 1: DOMAIN VÀ CANONICAL CONTRACT

## `P01-T01` — Domain request types

**Requirements:** `API-001` đến `API-005`, `SYS-002`, `REV-010`  
**Files:**

```text
internal/domain/request.go
internal/domain/content.go
internal/domain/conversation.go
internal/domain/model.go
```

**Công việc:**

- định nghĩa `GenerateRequest`;
- message/part;
- model selector;
- account policy;
- options;
- conversation state;
- không có cookie field;
- JSON tags ổn định.

**Tests:**

- JSON round-trip;
- reject unknown role/part;
- ensure no credential fields.

## `P01-T02` — Event và error types

**Requirements:** `API-001` đến `API-005`, Error taxonomy  
**Files:**

```text
internal/domain/event.go
internal/domain/response.go
internal/domain/error.go
```

**Công việc:**

- event types;
- sequence;
- terminal event invariant;
- engine constant;
- error codes.

## `P01-T03` — Contract schema

**Requirements:** `API-*`  
**Files:**

```text
api/internal-v1.openapi.yaml
tests/contract/schema_test.go
```

**Công việc:**

- mô tả internal API;
- không có public OpenAI/Gemini routes;
- không có provider field;
- engine enum chỉ một giá trị.

**Exit gate Phase 1:**

- schema compile;
- DTO round-trip;
- no cookie inference field;
- event lifecycle test pass.

---

# PHẦN VI — PHASE 2: CREDENTIAL VÀ ACCOUNT CORE

## `P02-T01` — Credential model

**Requirements:** `REV-002`, `REV-010`, `ACC-001` đến `ACC-004`, `SEC-005`  
**Nguồn:** `SRC-GO-002`, `SRC-PY-005`, `SRC-PY-006`  
**Files:**

```text
internal/geminiweb/credential.go
internal/geminiweb/cookie_store.go
internal/geminiweb/sapisid.go
internal/observability/redact.go
```

**Công việc:**

- parse JSON/full cookie;
- normalize cookie;
- derive SAPISIDHASH khi cần;
- validate permissions;
- atomic credential snapshot;
- mtime reload;
- version hash không chứa secret.

**Tests:**

- full cookie;
- partial cookie;
- malformed file;
- permission warning/fail policy;
- hot reload;
- redaction.

## `P02-T02` — Account state

**Requirements:** `ACC-009` đến `ACC-012`  
**Files:**

```text
internal/domain/account.go
internal/accounts/health.go
internal/accounts/cooldown.go
internal/accounts/limiter.go
```

**Công việc:**

- states: initializing/ready/degraded/unhealthy/cooldown;
- semaphore;
- error timestamps;
- cooldown exponential.

## `P02-T03` — Account pool

**Requirements:** `ACC-010`, `ACC-011`, `ACC-012`  
**Nguồn:** `SRC-PY-003`, `SRC-PY-004`, `SRC-NEW-004`  
**Files:**

```text
internal/accounts/pool.go
internal/accounts/selector.go
```

**Công việc:**

- add/remove/reload account;
- exact account;
- auto selection;
- sticky state;
- least-loaded scoring.

**Exit gate Phase 2:**

- secret never logged;
- hot reload atomic;
- pool selection deterministic in test;
- sticky account enforced.

---

# PHẦN VII — PHASE 3: REVERSE TRANSPORT VÀ BOOTSTRAP

## `P03-T01` — Reverse HTTP transport

**Requirements:** `REV-001`, `REV-005`, `SYS-001`, `SYS-003`, `REV-008`  
**Nguồn:** `SRC-GO-001`, `SRC-PY-004`, `SRC-PY-007`  
**Files:**

```text
internal/geminiweb/transport.go
internal/geminiweb/client.go
internal/geminiweb/transport_test.go
```

**Công việc:**

- HTTP client;
- proxy per account;
- cookie headers;
- auth user;
- timeout;
- TLS defaults;
- redirect policy;
- context cancellation;
- host allowlist.

**Không được:**

- browser;
- official endpoint;
- generic provider URL config.

## `P03-T02` — Bootstrap parser

**Requirements:** `ACC-005` đến `ACC-009`, `SRC-GO-001`  
**Files:**

```text
internal/geminiweb/bootstrap.go
internal/geminiweb/protocol/parser.go
fixtures/bootstrap/
```

**Công việc:**

- parse `SNlM0e`;
- build label;
- session ID;
- push ID;
- language;
- model IDs;
- sanitize fixtures.

## `P03-T03` — Session snapshot/lifecycle

**Requirements:** `ACC-005` đến `ACC-009`  
**Nguồn:** `SRC-GO-002`, `SRC-GO-008`  
**Files:**

```text
internal/geminiweb/session.go
internal/geminiweb/session_refresh.go
```

**Công việc:**

- atomic session;
- scheduled refresh;
- rotate fallback;
- health transitions;
- `sync.Once` close;
- graceful shutdown.

## `P03-T04` — Protocol profile v1

**Requirements:** `SYS-006`, `SYS-007`, `SYS-008`, `SRC-NEW-005`  
**Files:**

```text
internal/geminiweb/protocol/profile.go
internal/geminiweb/protocol/current.go
internal/geminiweb/protocol/fields.go
docs/PROTOCOL-PROFILES.md
```

**Công việc:**

- gom RPC ID/query/private indices;
- named constants;
- fixture version;
- no magic index outside profile.

**Exit gate Phase 3:**

- live/sanitized bootstrap parser;
- dynamic build label;
- no hardcoded default build label;
- account ready state;
- all reverse HTTP confined to `geminiweb`.

---

# PHẦN VIII — PHASE 4: MODEL REGISTRY VÀ ROUTING

## `P04-T01` — Registry

**Requirements:** `MOD-001` đến `MOD-005`  
**Nguồn:** `SRC-GO-001`, `SRC-NEW-003`  
**Files:**

```text
internal/models/registry.go
internal/models/discovery.go
internal/models/capability.go
```

**Công việc:**

- per-account registry;
- dedupe;
- entitlement;
- timestamps;
- LKG snapshot;
- no static source of truth.

## `P04-T02` — Resolver

**Files:**

```text
internal/models/resolver.go
internal/models/scoring.go
```

**Công việc:**

- exact;
- policy;
- refresh-on-miss;
- capability inference;
- scoring;
- resolved model metadata.

**Tests:**

- exact miss no fallback;
- HTML order permutation không đổi policy selection;
- image/thinking requirements;
- unhealthy account excluded.

## `P04-T03` — Capability probe

**Công việc:**

- chỉ gọi Gemini Web reverse;
- probe nhẹ;
- rate limited;
- không chạy khi bootstrap metadata đủ;
- cache result.

**Exit gate Phase 4:**

- no `cachedModels[0]`;
- no `default_model`;
- no `gemini_bl`;
- policy routing pass;
- exact strict pass.

---

# PHẦN IX — PHASE 5: REQUEST BUILDER VÀ NON-STREAM GENERATION

## `P05-T01` — Canonical converter

**Requirements:** `SYS-001`, `SYS-006`, `CON-*`  
**Nguồn:** `SRC-GO-007`, `SRC-PY-009`  
**Files:**

```text
internal/geminiweb/request_builder.go
internal/geminiweb/conversation.go
```

**Công việc:**

- message roles;
- text parts;
- file references;
- conversation metadata;
- reasoning policy;
- model field;
- profile-owned indices.

## `P05-T02` — Non-stream response decoder

**Nguồn:** `SRC-GO-006`, response parser repo Go  
**Files:**

```text
internal/geminiweb/response_decoder.go
fixtures/response/
```

**Công việc:**

- text;
- thoughts;
- candidates;
- model;
- conversation IDs;
- media metadata;
- finish reason.

## `P05-T03` — Provider generate

**Requirements:** `REV-001`, `REV-003`, `MOD-*`, `CON-*`  
**Files:**

```text
internal/geminiweb/provider.go
internal/runtime/service.go
internal/runtime/generate.go
```

**Công việc:**

- selection;
- semaphore;
- model;
- request;
- reverse call;
- decode;
- health update;
- no fallback.

## `P05-T04` — Non-stream API route

**Files:**

```text
internal/api/internal/generate.go
internal/api/internal/routes.go
```

**Tests:**

- auth;
- request validation;
- model resolution;
- engine field;
- conversation state;
- reverse transport called exactly once.

**Exit gate Phase 5:**

- first complete reverse generation;
- canonical response;
- no public compatibility route;
- no provider switch.

---

# PHẦN X — PHASE 6: TRUE STREAMING

## `P06-T01` — Stream framing parser

**Requirements:** `STR-001` đến `STR-007`  
**Nguồn:** `SRC-PY-001`, `SRC-PY-002`  
**Files:**

```text
internal/geminiweb/stream_decoder.go
internal/geminiweb/stream_state.go
fixtures/stream/
```

**Công việc:**

- chunk buffer;
- anti-XSSI;
- outer records;
- `wrb.fr`;
- inner JSON;
- cumulative text;
- delta;
- split record fixtures.

## `P06-T02` — Canonical event mapping

**Files:**

```text
internal/runtime/stream.go
```

**Công việc:**

- started;
- model resolved;
- text/thought delta;
- media;
- conversation;
- terminal event;
- sequence.

## `P06-T03` — Partial retry guard

**Requirements:** `STR-004`, `STR-005`  
**Công việc:**

- snapshot emitted prefix;
- retry only pre-output hoặc exact prefix;
- mismatch fail;
- metrics.

## `P06-T04` — SSE route và cancellation

**Files:**

```text
internal/api/internal/stream.go
internal/runtime/cancel.go
internal/api/internal/cancel.go
```

**Công việc:**

- flush;
- disconnect cancellation;
- request registry;
- heartbeat;
- terminal event guarantee.

**Exit gate Phase 6:**

- true upstream stream;
- no word-splitting;
- TTFT measurement;
- cancellation;
- retry guard tests.

---

# PHẦN XI — PHASE 7: UPLOAD VÀ MEDIA

## `P07-T01` — Upload core

**Requirements:** `MED-001` đến `MED-005`  
**Nguồn:** `SRC-GO-005`  
**Files:**

```text
internal/geminiweb/upload.go
internal/security/body_limit.go
internal/security/ssrf.go
fixtures/upload/
```

**Công việc:**

- MIME detection/allowlist;
- file count;
- per-file/total limits;
- content-push upload;
- timeout;
- cancellation;
- no base64 truncation.

## `P07-T02` — Generated media

**Requirements:** `MED-006` đến `MED-008`  
**Nguồn:** `SRC-GO-006`  
**Files:**

```text
internal/geminiweb/media.go
internal/security/media_hosts.go
fixtures/media/
```

**Công việc:**

- structured media parse;
- host allowlist;
- redirect policy;
- size/MIME;
- authenticated download;
- canonical event.

**Exit gate Phase 7:**

- upload test;
- malicious host blocked;
- no cookie redirect leak;
- generated media round-trip.

---

# PHẦN XII — PHASE 8: TOOL EMULATION

## `P08-T01` — Strict prompt envelope

**Requirements:** `TOOL-001` đến `TOOL-006`  
**Nguồn:** tool logic hai repo, nhưng viết lại strict  
**Files:**

```text
internal/geminiweb/tool_encoder.go
internal/geminiweb/tool_parser.go
internal/geminiweb/tool_validator.go
```

**Công việc:**

- nonce;
- explicit fenced envelope;
- name allowlist;
- JSON Schema;
- no raw JSON fallback;
- no execution.

## `P08-T02` — Backend opt-in

**Công việc:**

- mặc định disabled;
- request must opt-in;
- event metadata emulated;
- parse fail thành text hoặc typed error theo config.

**Exit gate Phase 8:**

- injection tests;
- unknown tool blocked;
- invalid args blocked;
- no server execution path.

---

# PHẦN XIII — PHASE 9: INTERNAL API, AUTH VÀ HEALTH

## `P09-T01` — Server lifecycle

**Nguồn:** repo Go server/Fx/Zap  
**Files:**

```text
internal/api/internal/server.go
internal/app/lifecycle.go
```

**Công việc:**

- graceful shutdown;
- request ID;
- body limits;
- timeouts;
- no CORS by default.

## `P09-T02` — Service authentication

**Requirements:** `API-006`, `API-008`, `SEC-001` đến `SEC-004`  
**Files:**

```text
internal/api/internal/auth.go
internal/security/service_token.go
```

**Công việc:**

- inference token;
- admin token;
- constant-time;
- no query token.

## `P09-T03` — Models/accounts routes

**Files:**

```text
internal/api/internal/models.go
internal/api/internal/accounts.go
```

**Công việc:**

- redact secrets;
- expose exact models/policies;
- account health;
- no cookie/build token.

## `P09-T04` — Health routes

**Requirements:** `OBS-*`, health section  
**Files:**

```text
internal/api/internal/health.go
```

**Công việc:**

- live;
- ready;
- providers;
- fixed engine;
- per-account state.

**Exit gate Phase 9:**

- auth pass;
- secret redaction;
- readiness tracks account;
- route inventory only internal.

---

# PHẦN XIV — PHASE 10: OBSERVABILITY VÀ OPERATIONS

## `P10-T01` — Structured logging

**Requirements:** `OBS-001` đến `OBS-003`, `SEC-005` đến `SEC-008`  
**Files:**

```text
internal/observability/logger.go
internal/observability/redact.go
```

**Công việc:**

- fields chuẩn;
- no prompt/body;
- no secret;
- debug opt-in guarded.

## `P10-T02` — Metrics

**Files:**

```text
internal/observability/metrics.go
```

**Công việc:**

- request;
- TTFT;
- account health;
- session refresh;
- protocol errors;
- fallback-attempt metric luôn zero trừ khi guard catches bug.

## `P10-T03` — Operations docs

**Files:**

```text
docs/OPERATIONS.md
docs/SECURITY-MODEL.md
```

**Nội dung:**

- provision account;
- rotate credential;
- diagnose 400/403/429;
- protocol drift;
- rollback;
- log redaction;
- no official fallback.

**Exit gate Phase 10:**

- dashboards/metrics names stable;
- operator runbook complete;
- secret tests pass.

---

# PHẦN XV — PHASE 11: DEPLOYMENT VÀ NETWORK ENFORCEMENT

## `P11-T01` — Docker hardening

**Nguồn:** `SRC-GO-010`  
**Files:**

```text
Dockerfile
deploy/docker/
compose.yml
```

**Công việc:**

- multi-stage;
- non-root;
- read-only rootfs;
- tmpfs;
- secret mount;
- healthcheck;
- resource limits.

## `P11-T02` — Network policy

**Requirements:** `REV-008`, `SEC-009`, `SEC-010`  
**Files:**

```text
deploy/kubernetes/network-policy.yaml
deploy/kubernetes/deployment.yaml
deploy/kubernetes/service.yaml
```

**Công việc:**

- backend → runtime only;
- backend deny Gemini Web;
- runtime allow reverse hosts;
- runtime deny official hosts;
- runtime not public.

## `P11-T03` — Replica/account strategy

**Requirements:** `ADR-004`  
**Công việc:**

- one replica initial;
- static account shard;
- document future lease;
- no uncontrolled concurrent same account.

**Exit gate Phase 11:**

- container scan pass;
- non-root;
- network policy validated;
- official endpoints blocked.

---

# PHẦN XVI — PHASE 12: FULL TEST, AUDIT VÀ RELEASE

## `P12-T01` — Test matrix completion

**Requirements:** `TST-*`  
**Files:**

```text
docs/TEST-MATRIX.md
tests/contract/
tests/integration/
tests/reverse_only/
tests/security/
```

**Công việc:**

- map every requirement to test;
- no untested REV;
- fixture sanitize.

## `P12-T02` — Live smoke suite

**Công việc:**

- operator-owned credential only;
- bootstrap;
- model list;
- text;
- stream;
- conversation;
- upload;
- media;
- refresh;
- reload;
- cancel.

Không commit output chứa dữ liệu riêng.

## `P12-T03` — Source inheritance audit

**Files:**

```text
docs/SOURCE-INHERITANCE.md
NOTICE
```

**Công việc:**

- liệt kê function port;
- license compatibility;
- attribution;
- không copy README claim;
- ghi phần viết lại.

## `P12-T04` — Reverse-only final audit

Checklist:

```text
[ ] No official API SDK
[ ] No official API host
[ ] No browser automation
[ ] No multi-provider abstraction
[ ] No provider config
[ ] No cookie in inference DTO
[ ] No simulated streaming
[ ] No default upstream model
[ ] No hardcoded build label
[ ] No silent fallback
[ ] No public compatibility routes
[ ] Backend cannot reach Gemini Web directly
[ ] Runtime cannot reach official endpoints
[ ] Engine reported as gemini_web_reverse
[ ] Failure returns error, not alternate path
```

## `P12-T05` — Release candidate

- tag `v0.1.0-rc.1`;
- reproducible build;
- SBOM;
- image digest;
- rollback image;
- deployment checklist;
- known protocol profile version.

**Exit gate Phase 12:**

- all tests pass;
- live smoke pass;
- reverse-only audit signed;
- docs linked;
- release candidate deployable.

---

# PHẦN XVII — CHI TIẾT TEST CASE BẮT BUỘC

## 8. Reverse-only negative tests

### Case R1 — Config cố chọn official

Input:

```yaml
runtime:
  engine: gemini_api
```

Expected:

```text
startup fail: engine_not_allowed
```

### Case R2 — Official API key xuất hiện

Input:

```yaml
google_api_key: secret
```

Expected:

```text
startup fail: forbidden_config_key
```

### Case R3 — Reverse provider down

Expected:

```text
retry/refresh/rotate
→ response.failed
```

Must not:

```text
call official API
```

### Case R4 — Cookie trong generate request

Input có trường `cookie`.

Expected:

```text
400 invalid_request
```

### Case R5 — Exact model miss

Expected:

```text
refresh registry once
→ model_not_available
```

Must not:

```text
select another model
```

### Case R6 — Stream decoder unavailable

Expected:

```text
response.failed upstream_protocol_changed
```

Must not:

```text
buffer full response and simulate words
```

### Case R7 — Browser dependency added

Expected:

```text
CI fail
```

### Case R8 — Official host string added in production code

Expected:

```text
CI fail
```

---

# PHẦN XVIII — API CONTRACT TEST SEQUENCE

## 9. Non-stream

1. authenticate;
2. validate DTO;
3. select account;
4. resolve model;
5. reverse transport;
6. decode;
7. response engine;
8. conversation state;
9. release semaphore.

Assertions:

- request ID preserved;
- engine fixed;
- account/model disclosed;
- no secret;
- no fallback.

## 10. Stream

Expected order:

```text
response.started
model.resolved
(text.delta | thought.delta | media.generated)*
conversation.updated?
usage.updated?
response.completed
```

Failure order:

```text
response.started
model.resolved?
...partial events...
response.failed
```

Exactly one terminal event.

---

# PHẦN XIX — FILE OWNERSHIP VÀ DEPENDENCY DIRECTION

## 11. Dependency rule

```text
api/internal
  → runtime
  → accounts + models + geminiweb
  → domain
```

`geminiweb` có thể dùng domain nhưng domain không biết geminiweb.

Forbidden:

```text
domain → geminiweb
api → raw HTTP Gemini
backend adapters inside runtime
```

## 12. File owner map

| Area | Owner role |
|---|---|
| `geminiweb/protocol` | Reverse protocol specialist |
| `stream_decoder` | Streaming specialist |
| `accounts/session` | Runtime core |
| `api/internal` | Backend contract |
| `security` | Security reviewer |
| `fixtures` | Protocol/test maintainer |
| deployment | Platform reviewer |

Một AI có thể làm mọi vai trò, nhưng phải review theo từng góc nhìn.

---

# PHẦN XX — REVIEW PROMPTS CHO AI

## 13. Prompt review reverse-only

```text
Hãy review diff này chỉ theo REV-001 đến REV-012.
Tìm mọi đường dẫn có thể:
- gọi API chính thức;
- dùng provider khác;
- dùng browser automation;
- nhận cookie trong request;
- silent fallback;
- simulated streaming.
Trả danh sách file:dòng, mức độ và test cần bổ sung.
Không đề xuất API chính thức làm giải pháp.
```

## 14. Prompt review source inheritance

```text
Đối chiếu diff với docs/SOURCE-INHERITANCE.md.
Xác định:
- logic port từ repo Go;
- logic port từ repo Python;
- logic viết mới;
- phần có nguy cơ copy sai hành vi;
- attribution/license cần cập nhật.
```

## 15. Prompt review protocol

```text
Kiểm tra mọi private payload index và parser.
Mọi index phải thuộc protocol profile, có tên và fixture test.
Không chấp nhận magic number ngoài profile.
Không đề xuất browser automation hoặc official API.
```

## 16. Prompt review security

```text
Kiểm tra cookie/token có thể lọt qua:
- logs;
- errors;
- metrics;
- traces;
- response DTO;
- redirects;
- crash output.
Kiểm tra backend không thể truyền cookie trong inference request.
```

---

# PHẦN XXI — ƯỚC LƯỢNG THỨ TỰ THỰC HIỆN

Không gắn thời gian cứng cho AI; dùng dependency order:

```text
P00 guards
  ↓
P01 contract
  ↓
P02 credentials/accounts
  ↓
P03 transport/bootstrap
  ↓
P04 models
  ↓
P05 non-stream
  ↓
P06 stream
  ↓
P07 media
  ↓
P08 tools
  ↓
P09 API/auth/health
  ↓
P10 observability
  ↓
P11 deployment
  ↓
P12 audit/release
```

Có thể song song sau Phase 3:

- model tests;
- API schema;
- deployment skeleton;
- observability skeleton.

Không song song khi thay protocol profile và stream decoder nếu dùng cùng fixture.

---

# PHẦN XXII — DEFINITION OF READY CHO MỖI TASK

Task chỉ bắt đầu khi:

- requirements rõ;
- source file tham khảo đã xác định;
- fixture/test input có sẵn;
- không cần credential trong code;
- dependency phase trước hoàn thành;
- không vi phạm reverse-only.

# PHẦN XXIII — DEFINITION OF DONE CHO MỖI TASK

Task chỉ done khi:

- code compile;
- unit test pass;
- relevant contract test pass;
- reverse-only scan pass;
- no secret in diff;
- docs tracking cập nhật;
- source inheritance cập nhật;
- lint pass;
- error behavior rõ;
- không có TODO che logic cốt lõi.

---

# PHẦN XXIV — MA TRẬN TASK → KIẾN TRÚC

| Phase | Requirement chính | Nguồn kế thừa |
|---|---|---|
| P00 | `REV-001..012`, `SYS-009..010` | Mới |
| P01 | `API-001..005`, `REV-010` | Mới |
| P02 | `ACC-001..012`, `SEC-005` | Go + Python |
| P03 | `REV-001`, `REV-005`, `ACC-005..009` | Go + Python |
| P04 | `MOD-001..005` | Go + mới |
| P05 | `CON-*`, `SYS-006` | Go + Python |
| P06 | `STR-001..007` | Python |
| P07 | `MED-001..008` | Go |
| P08 | `TOOL-001..006` | Hai repo + viết lại |
| P09 | `API-006..008`, `SEC-001..004` | Go + mới |
| P10 | `OBS-001..003`, `SEC-005..008` | Mới |
| P11 | `REV-008`, `SEC-009..010` | Go + mới |
| P12 | `TST-*`, toàn bộ `REV-*` | Tất cả |

---

# PHẦN XXV — RỦI RO VÀ CÁCH AI PHẢI XỬ LÝ

## 17. Upstream đổi protocol

AI phải:

1. thu fixture mới đã sanitize;
2. so sánh record;
3. thêm profile/parser;
4. chạy regression;
5. giữ profile cũ nếu còn account dùng;
6. báo `upstream_protocol_changed` nếu chưa sửa.

AI không được:

- đổi provider;
- dùng browser;
- gọi official API.

## 18. Cookie hết hạn

AI phải:

- refresh;
- rotate theo logic hỗ trợ;
- mark account unhealthy;
- trả lỗi vận hành;
- hướng operator cập nhật credential.

Không được tự lấy cookie từ browser hoặc máy người dùng.

## 19. Model biến mất

AI phải:

- refresh discovery;
- exact request lỗi;
- policy request chọn model reverse khác nếu capability phù hợp;
- response công khai resolved model.

Không được map sang official model.

## 20. Rate limit

AI phải:

- account cooldown;
- backoff;
- chuyển reverse account khác trước stream nếu policy cho phép;
- trả rate-limited khi hết account.

Không được dùng API provider khác.

---

# PHẦN XXVI — RELEASE CHECKLIST CUỐI

```text
ARCHITECTURE
[ ] Hai file tài liệu liên kết
[ ] Mọi task map requirement
[ ] Source inheritance đầy đủ

REVERSE CORE
[ ] Bootstrap động
[ ] Build label động
[ ] Session refresh
[ ] Cookie rotation
[ ] Model discovery
[ ] Private request builder
[ ] True stream decoder

RUNTIME
[ ] Canonical non-stream
[ ] Canonical SSE
[ ] Cancel
[ ] Account pool
[ ] Model router
[ ] Conversation state
[ ] Upload
[ ] Generated media
[ ] Optional emulated tools

SECURITY
[ ] Service auth
[ ] Admin auth
[ ] Redaction
[ ] Secret permissions
[ ] Redirect safety
[ ] Body/file limits
[ ] Network policy

REVERSE-ONLY
[ ] No official API
[ ] No Vertex AI
[ ] No OAuth provider replacement
[ ] No browser automation
[ ] No alternate provider
[ ] No fallback
[ ] No cookie per inference request
[ ] Engine fixed
[ ] Egress enforced

QUALITY
[ ] Unit tests
[ ] Contract tests
[ ] Integration tests
[ ] Live smoke
[ ] Fixture sanitized
[ ] CI scans
[ ] Container scan
[ ] SBOM

OPERATIONS
[ ] Health/readiness
[ ] Metrics
[ ] Runbook
[ ] Credential reload
[ ] Rollback
```

---

# PHẦN XXVII — OUTPUT CUỐI CỦA CODING AI

Khi hoàn tất, AI phải trả báo cáo:

```markdown
# Implementation Report

## Version
## Commit/tag
## Protocol profile
## Completed tasks
## Requirements coverage
## Source inheritance summary
## Test results
## Reverse-only audit
## Known limitations
## Deployment instructions
## Rollback instructions
```

Báo cáo phải tuyên bố rõ:

```text
Inference engine: gemini_web_reverse
Official API fallback: disabled and absent
Browser automation: absent
Alternative providers: absent
```

---

# KẾT LUẬN

Plan này triển khai đúng một đường:

```text
Backend canonical request
  → Gemini Web Runtime
  → Gemini Web reverse transport
  → private Gemini Web protocol
  → canonical response/event
```

Mọi task, test, CI guard và deployment policy đều nhằm bảo đảm hệ thống không thể âm thầm chuyển sang:

- Gemini API chính thức;
- Vertex AI;
- OAuth provider;
- browser automation;
- OpenAI/Anthropic/local model;
- bất kỳ fallback inference nào khác.

Khi reverse Gemini Web không hoạt động, hệ thống phải **sửa reverse, refresh session, đổi reverse account hoặc trả lỗi**. Không được thay cơ chế.
