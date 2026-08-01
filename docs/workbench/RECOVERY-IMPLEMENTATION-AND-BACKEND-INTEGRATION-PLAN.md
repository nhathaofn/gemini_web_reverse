# Kế hoạch phục hồi, hoàn thiện và tích hợp backend

Status: `not_started`

Authority: `GWR-ARCH-001` trước, sau đó `GWR-PLAN-001`.

Phạm vi của tài liệu này là phục hồi checkout hiện tại, hoàn thiện đúng chuỗi
Phase 2 đến Phase 12 và tạo đủ bằng chứng để một backend ứng dụng dùng được
Canonical Runtime API. Đây không phải kiến trúc mới, không thay thế plan gốc và
không mở thêm đường inference.

## 1. Kết quả bắt buộc

Sau khi hoàn thành toàn bộ kế hoạch và tất cả cổng Phase 12 đạt `verified`, hệ
thống phải có đúng một đường production:

```text
Backend ứng dụng
  -> Canonical Runtime API
  -> runtime.Service
  -> account selector + exact/policy model resolver
  -> GeminiWebReverseProvider
  -> Gemini Web private reverse HTTP protocol
  -> canonical response hoặc canonical SSE event
```

Kết quả chỉ được tuyên bố ổn định và sẵn sàng nối backend khi đồng thời đạt:

- checkout sạch có thể tái lập từ Git, gồm cả hai reference tại đúng commit;
- binary `cmd/runtime` tồn tại, build được và khởi động được;
- non-stream, true streaming, cancellation, conversation, upload/media và
  tool emulation opt-in đi qua cùng một concrete reverse provider;
- backend gọi được toàn bộ canonical route bằng service authentication mà
  không truyền cookie, session, provider hoặc private-protocol metadata;
- mọi suite unit, contract, integration, security, reverse-only và deployment
  đều pass trên cùng một commit;
- live smoke có credential do operator cấp và staging network enforcement đều
  pass; nếu thiếu quyền hoặc môi trường thì release giữ trạng thái `blocked`.

Không dùng kết quả mock/local fixture để thay cho live-smoke hoặc staging
network evidence.

## 2. Ranh giới không được thay đổi

1. Không thêm official Gemini API, SDK chính thức, API key fallback, anonymous
   non-reverse route hoặc bất kỳ inference engine thứ hai nào.
2. Không thêm browser automation, DOM, Playwright, Selenium, Chromedp hoặc CDP
   vào runtime code, dependency, image hay deployment.
3. Không tạo provider factory, registry, router, plugin hoặc fallback provider.
   Production chỉ được chứa `GeminiWebReverseProvider`.
4. Không đổi route, DTO field, event type, error code hoặc
   `engine=gemini_web_reverse`. Mọi đề nghị thay contract phải chỉ ghi vào
   `docs/workbench/CONTRACT-CHANGE-PROPOSALS.md` và dừng chờ phê duyệt.
5. Chỉ `internal/geminiweb` được biết cookie, session token, build label,
   `wrb.fr`, anti-XSSI, upload protocol và private payload index.
6. `internal/api/internal` chỉ dùng domain DTO và `runtime.Service`; package API
   không được dựng Gemini HTTP request.
7. Exact model phải exact-match hoặc trả `model_not_available`. Chỉ policy alias
   mới được chọn động.
8. Streaming phải đọc byte từ upstream và giải mã tuần tự. Không gọi
   non-stream để giả stream, không chia chuỗi đã hoàn tất và không sleep để tạo
   delta.
9. Runtime không nhận hoặc lấy credential từ request/backend/browser. Cookie và
   session chỉ do operator provision qua secret/file cấu hình.
10. Không log prompt, body, raw upstream body, cookie, token, session, tool
    content hoặc credential value.

## 3. Baseline phải sửa trước khi triển khai

Baseline được xác nhận bằng đọc code và lệnh chẩn đoán ngày 2026-08-01:

| Hiện trạng | Bằng chứng | Hệ quả |
|---|---|---|
| `internal/runtime` không có trong filesystem và Git tree | API, app và test vẫn import package này | module không compile; production orchestration bị thiếu |
| `cmd/runtime` không có trong filesystem và Git tree | `go build ./cmd/runtime` không có target | không có runtime binary để backend kết nối |
| `.gitignore` dùng pattern không neo `runtime` | pattern này match cả `internal/runtime` và `cmd/runtime` | file production có thể bị bỏ khỏi commit mà không báo |
| Full suite và build hiện tại fail vì thiếu `internal/runtime` | lỗi package not found | bằng chứng pass ở commit cũ không tái lập được |
| Workbench vẫn ghi nhiều task `verified` | trái với checkout/build hiện tại | phải reset trạng thái trước khi tiếp tục |
| Hai đường reference là gitlink nhưng repository thiếu `.gitmodules` | clone mới không tự tái lập reference | source inheritance chưa reproducible |

Hai reference đã được clone cục bộ để lập kế hoạch, đúng gitlink commit:

| Reference | Commit bắt buộc | Vai trò |
|---|---|---|
| `references/gemini-web-to-api` | `9792a984c889a153fea69c8373ab5f13138bc16a` | Go reverse transport/bootstrap/request/upload/conversation/media evidence |
| `references/gemini-web2api` | `9c3d2fec23a4249c92cd135e2763a1e51592e2b8` | true-stream framing/cumulative delta và auth/account-header evidence |

Reference chỉ là nguồn đọc. Chúng không được import vào production module và
README của chúng không phải bằng chứng protocol.

## 4. Ma trận kế thừa trực tiếp

| Nguồn trực tiếp | Được kế thừa sau khi viết lại theo boundary | Bị loại bỏ bắt buộc |
|---|---|---|
| Go: `internal/modules/providers/gemini_service.go` | bootstrap extraction, session/build facts, dynamic model discovery, account-bound reverse request shape | first-cached-model default, prefix model fallback, static build/model/push defaults, compatibility provider surface, raw response snippets trong error |
| Go: `gemini_upload.go` | content-push sequence và header/request semantics có direct-code evidence | static push ID, raw response body trong error, redirect hoặc host trust không kiểm soát |
| Go: `gemini_chat_session.go` | continuation tuple và conversation identifiers có source evidence | state global hoặc state thuộc runtime thay cho backend |
| Go: generated-media source/tests | structured media extraction idea | trả private URL chưa kiểm chứng hoặc fetch redirect không kiểm soát |
| Python: `gemini_web2api/gemini.py` | SAPISIDHASH, account header, incremental `wrb.fr` record parse, cumulative-prefix delta | static build label/model map, full-generate fallback khi thiếu stream client, blocking sleep retry, permissive unknown-model fallback |
| Python: `multimodal.py` | multimodal request intent | arbitrary remote fetch, static upload defaults, URL/body logging |
| Python: `tools.py` | chỉ dùng để nhận diện envelope intent | permissive JSON repair, fabricated IDs, fallback `{}`, silent malformed ignore hoặc tuyên bố runtime thực thi tool |

Mọi private index lấy từ nguồn trên phải chuyển thành named constant trong
`internal/geminiweb/protocol`, có sanitized fixture và test. Nếu không có direct
source hoặc fixture, task phải chuyển `blocked`; không được đoán.

## 5. Kỷ luật thực thi

### 5.1. Trình tự

```text
Repository recovery gate
  -> Phase 2 -> Phase 3 -> Phase 4 -> Phase 5 -> Phase 6
  -> Phase 7 -> Phase 8 -> Phase 9 -> Phase 10 -> Phase 11
  -> pre-Phase-12 code-reading integration audit
  -> Phase 12 verification, live smoke, audit và release gate
```

Không chạy song song các phase có dependency. Một phase chỉ đóng khi cổng đọc
code của phase đó đạt và workbench đã cập nhật.

### 5.2. Record bắt buộc trước mỗi task

Trước khi sửa code của từng task, tạo/cập nhật entry check trong
`docs/workbench/` với đủ:

- task ID và requirement IDs;
- direct source file/function/commit được kế thừa;
- hành vi source bị loại bỏ;
- file production/test/document task sở hữu;
- trạng thái một trong `not_started`, `in_progress`,
  `implemented_unverified`, `blocked`, `verified`;
- test sẽ viết, fixture dùng và điều kiện pass;
- dependency direction và reverse-only review.

### 5.3. Quy tắc test

- Phase 2 đến Phase 11: viết hoặc sửa test cùng implementation nhưng không chạy
  test, build, vet, scanner hay container command.
- Cuối mỗi phase chỉ làm code-reading audit, search tĩnh và cập nhật deferred
  test list.
- Phase 12 là lần đầu chạy toàn bộ verification matrix.
- `verified` chỉ được dùng sau khi command tương ứng thực sự pass trên commit
  hiện tại. Không tái sử dụng pass record của checkout khác.

## 6. Repository recovery gate

Đây là cổng toàn vẹn source control, không phải phase kiến trúc mới.

### G-01 — Sửa tracking và reference reproducibility

Requirements: `ADR-001`, `REV-007`, `REV-012`, `P00-T01`, `P12-T01`.

Owned files:

- `.gitignore`;
- `.gitmodules`;
- `docs/workbench/CURRENT-PHASE.md`;
- `docs/workbench/TASK-LEDGER.md`;
- `docs/workbench/TEST-VERIFICATION.md`;
- `docs/audit/TEST-VERIFICATION.md`;
- `docs/workbench/SOURCE-MAP.md`.

Thực hiện:

1. Neo binary ignore ở repository root (`/runtime`, `/runtime.exe`) để không
   match `internal/runtime` hoặc `cmd/runtime`.
2. Bổ sung `.gitmodules` cho hai gitlink và URL canonical; pin đúng hai commit
   ở mục 3.
3. Dùng `git check-ignore --no-index` để chứng minh các production path không
   còn bị ignore; lệnh này là kiểm tra source-control, không phải chạy test.
4. Reset mọi task đang `verified` về `implemented_unverified` nếu code còn tồn
   tại, hoặc `not_started` nếu owned production file đang thiếu. Các pass record
   cũ được giữ lại với nhãn historical/non-reproducible, không xóa lịch sử.
5. Ghi rõ `P12-T01`, `P12-T04`, `P12-T05` chưa thể verified trên checkout mới.

Exit gate:

- clone sạch có thể materialize hai reference đúng commit;
- `internal/runtime/**` và `cmd/runtime/**` không bị ignore;
- workbench không còn tuyên bố checkout hiện tại pass full suite/build;
- working tree chỉ chứa thay đổi recovery đã liệt kê.

## 7. Phase 2 — Credential và account core

Mục tiêu: có snapshot credential bất biến, account state và selector đủ để
runtime chọn đúng reverse account mà không lộ secret.

| Task | Requirement | Công việc bắt buộc | Owned code/test |
|---|---|---|---|
| `P02-T01` | `REV-002`, `REV-010`, `ACC-001..004`, `SEC-005` | Rà parser cookie, SAPISID source, permission-safe file load, mtime reload và atomic immutable snapshot. In-flight request phải giữ snapshot cũ. Cấm credential trong DTO/log/error. | `internal/geminiweb/{credential,cookie_store,sapisid}.go`, `internal/observability/redact.go`, test tương ứng |
| `P02-T02` | `ACC-009..012` | Hoàn thiện state machine `initializing/ready/degraded/cooldown/disabled`, typed transition reason, exponential bounded cooldown và semaphore theo account. | `internal/domain/account.go`, `internal/accounts/{health,cooldown,limiter}.go`, test tương ứng |
| `P02-T03` | `ACC-010..012`, `REV-003` | Hoàn thiện registry/pool và deterministic selector cho `auto`/`exact`. Sticky conversation chỉ dùng account đã gắn; trước sticky có thể chọn account reverse khác còn eligible theo policy. | `internal/accounts/{pool,selector}.go`, `internal/app/module.go`, test tương ứng |

Code-reading exit gate:

- không có đường credential từ inference DTO;
- snapshot/reload không mutate object đang dùng;
- selector không biết provider khác và không tạo inference;
- mọi acquire đều có kế hoạch release bằng `defer`;
- tests được ghi vào `DEFERRED-TESTS.md`, chưa chạy.

## 8. Phase 3 — Reverse transport, bootstrap và protocol profile

Mục tiêu: account-bound HTTP client có host/redirect policy cố định và session
facts được bootstrap động từ Gemini Web.

| Task | Requirement | Công việc bắt buộc | Owned code/test |
|---|---|---|---|
| `P03-T01` | `REV-001`, `REV-005`, `REV-008`, `SYS-001`, `SYS-003` | Dựng direct HTTPS transport, auth/header ở request time, proxy policy, timeout, bounded body, redirect validation từng hop và không forward cookie sang host không tin cậy. | `internal/geminiweb/{transport,client}.go`, tests |
| `P03-T02` | `ACC-005..009` | Parse bootstrap anti-XSSI/HTML facts bằng bounded parser; lấy session/build/language/model records từ response thật; lỗi shape phải typed thành protocol/session error. | `internal/geminiweb/bootstrap.go`, `internal/geminiweb/protocol/parser.go`, sanitized fixtures/tests |
| `P03-T03` | `ACC-005..009`, `REV-003` | Publish immutable session snapshot; coalesce refresh; rotate credential chỉ theo policy; giữ same account khi conversation sticky; context cancellation xuyên suốt. | `internal/geminiweb/{session,session_refresh}.go`, `internal/app/module.go`, tests |
| `P03-T04` | `SYS-006..008`, `REV-012` | Gom RPC ID, form/query key, private indices và record shape vào named protocol profile. Mỗi fact phải trỏ direct source hoặc fixture. | `internal/geminiweb/protocol/{profile,current,fields}.go`, `docs/PROTOCOL-PROFILES.md`, fixtures/tests |

Không được dùng static build label, static push ID, static language hoặc static
model làm source of truth. Default kỹ thuật chỉ được tồn tại nếu tài liệu kiến
trúc cho phép rõ và không thay thế bootstrap fact.

Code-reading exit gate:

- mọi reverse call dùng account-bound `Client` và fixed host policy;
- chỉ package `geminiweb` biết private protocol;
- raw response/body không đi vào log hoặc error;
- protocol drift fail closed thành canonical error ở layer trên;
- tests/fixtures đã viết nhưng chưa chạy.

## 9. Phase 4 — Dynamic model registry và resolver

Mục tiêu: account/model được resolve từ bootstrap evidence, không silent
fallback.

| Task | Requirement | Công việc bắt buộc | Owned code/test |
|---|---|---|---|
| `P04-T01` | `MOD-001..005` | Chuẩn hóa model records theo account, dedupe, timestamp, entitlement/capability evidence và immutable last-known-good snapshot có freshness. | `internal/models/{registry,discovery,capability}.go`, app wiring, tests |
| `P04-T02` | `MOD-001..005`, `REV-011` | Exact selector chỉ exact-match; miss kích hoạt một bounded refresh rồi trả `model_not_available`. Policy alias dùng deterministic scoring trên eligible account/model, không dùng first item/default model. | `internal/models/{resolver,scoring}.go`, tests |
| `P04-T03` | `MOD-001..005`, `REV-001` | Capability probe phải rate-limited/coalesced, account-bound và chỉ đi qua reverse transport; không phát minh capability khi evidence thiếu. | `internal/models/probe.go`, `internal/geminiweb/model_probe.go`, tests |

Code-reading exit gate:

- resolved account và resolved model luôn là một binding nhất quán;
- model list cache không trở thành static source of truth;
- exact miss không prefix-match hoặc chọn item đầu;
- tests deferred bao phủ stale registry, refresh-on-miss, account filtering và
  deterministic policy.

## 10. Phase 5 — Request builder và non-stream generation

Mục tiêu: phục hồi production orchestration đang thiếu và hoàn tất canonical
non-stream path.

### `P05-T01` — Canonical converter

Requirements: `SYS-001`, `SYS-006`, `CON-001..005`.

1. Convert canonical roles/parts/history thành private request chỉ trong
   `internal/geminiweb`.
2. Conversation continuation chỉ dùng tuple/index đã có direct-source evidence.
3. Dùng model đã resolve chính xác; request builder không tự chọn model/account.
4. Unsupported option hoặc private mapping chưa có evidence phải fail closed.
5. Upload reference và tool plan chỉ được nhận dưới dạng typed internal input.

Owned files: `internal/geminiweb/{request_builder,conversation}.go`, protocol
profile và tests.

### `P05-T02` — Non-stream decoder

Requirements: `SYS-001`, `SYS-006`, `CON-*`.

1. Parse anti-XSSI, outer `wrb.fr`, inner payload và candidate bằng bounded
   decoder.
2. Không log hoặc nhúng raw body vào error.
3. Response ID/finish reason chỉ map khi direct source/fixture chứng minh; nếu
   không thì giữ optional và omit, không đoán index.
4. Malformed/private shape change trả typed `upstream_protocol_changed`.

Owned files: `internal/geminiweb/response_decoder.go`, sanitized fixtures/tests.

### `P05-T03` — Concrete provider và runtime generate

Requirements: `REV-001`, `REV-003`, `REV-006`, `REV-009`, `MOD-*`, `CON-*`.

Tạo lại các file đang thiếu:

- `internal/runtime/service.go`;
- `internal/runtime/generate.go`;
- `internal/runtime/generate_test.go`.

Luồng bắt buộc trong `runtime.Service.Generate`:

1. Validate canonical request trước mọi side effect.
2. Đăng ký request context/cancellation ownership.
3. Chọn sticky/exact/auto account từ `accounts.Pool`.
4. Acquire account limiter và luôn release.
5. Resolve exact/policy model trong đúng account eligibility set.
6. Chọn concrete account-bound `GeminiWebReverseProvider` bằng binding nội bộ đã
   dựng sẵn; không dùng provider interface mở/factory.
7. Chuẩn bị tool plan nếu global config và request đều opt-in.
8. Gọi đúng một reverse provider path.
9. Map decoded output sang canonical response với
   `engine=gemini_web_reverse`, requested/resolved model/account và conversation.
10. Cập nhật health/cooldown bằng typed outcome, không bằng raw error/body.
11. Retry/refresh/rotate chỉ theo `REV-003`: trước sticky có thể đổi eligible
    reverse account; sau sticky chỉ same account. Không có alternate engine.

`internal/app/module.go` phải inject đầy đủ pool, resolver, concrete provider
bindings, config policy, cancellation registry, observer và clock. Không để
unused production component hoặc no-op success.

### `P05-T04` — Canonical non-stream API

Requirements: `API-001..005`, `REV-009`, `REV-010`.

- route giữ nguyên `POST /internal/v1/generate`;
- strict JSON decode, unknown-field rejection và body limit;
- chỉ gọi `runtime.Service.Generate` một lần;
- map canonical typed error/status, không lộ upstream payload;
- không thêm OpenAI compatibility route, provider field hoặc cookie header.

Code-reading exit gate:

- route -> service -> selector -> resolver -> concrete reverse provider ->
  transport -> builder -> decoder -> canonical response nối liền;
- grep production không có provider registry/fallback/official API;
- generate test chứng minh một reverse call và fixed engine, nhưng chưa chạy.

## 11. Phase 6 — True streaming và cancellation

Mục tiêu: stream trực tiếp từ upstream bytes đến flushed canonical SSE.

| Task | Requirement | Công việc bắt buộc | Owned code/test |
|---|---|---|---|
| `P06-T01` | `STR-001..007`, `SYS-006..008` | Incremental byte framer xử lý anti-XSSI, numeric-length/multi-record `wrb.fr`, split boundaries, bounded buffers, strict inner payload; cumulative candidate state sinh exact delta. | `internal/geminiweb/{stream_decoder,stream_state}.go`, sanitized fixtures/tests |
| `P06-T02` | `API-001..005`, `STR-001..003` | Concrete provider đọc upstream body đang mở; runtime phát `response.started`, `model.resolved`, record-derived delta/thought/tool/media/conversation/usage và đúng một terminal event. | `internal/geminiweb/provider_stream.go`, `internal/runtime/stream.go`, tests |
| `P06-T03` | `STR-004..005`, `REV-003` | Partial retry chỉ same account/model/session policy; cumulative prefix mới phải bắt đầu bằng prefix đã phát. Mismatch dừng với canonical failure, không ghép hai câu trả lời. | provider/runtime retry state và tests |
| `P06-T04` | `API-005`, `STR-003`, `STR-006..007` | Active request registry, exact SSE/cancel routes, flush từng event, comment heartbeat, idle timeout, disconnect/cancel truyền context lên transport. | `internal/runtime/cancel.go`, `internal/api/internal/{stream,cancel}.go`, route/tests |

File đang thiếu phải được phục hồi trong phase này:

- `internal/runtime/stream.go`;
- `internal/runtime/cancel.go`;
- `internal/runtime/{stream,cancel}_test.go`.

Không kế thừa Python behavior fallback từ stream sang full generation. Thiếu
stream client hoặc parse failure phải trả canonical failure.

Code-reading exit gate:

- không buffer full response trước event đầu;
- không chia word/character và không sleep tạo nhịp;
- sequence tăng đơn điệu, `model.resolved` trước output, đúng một terminal;
- cancel/disconnect đóng upstream body/context và giải phóng limiter;
- deferred tests bao phủ split record, malformed record, idle timeout, retry
  prefix, flush, heartbeat và cancellation.

## 12. Phase 7 — Upload và generated media

| Task | Requirement | Công việc bắt buộc | Owned code/test |
|---|---|---|---|
| `P07-T01` | `MED-001..005` | Validate base64/size/MIME, materialize bounded bytes, upload bằng selected account qua fixed content-push path, thay inline input bằng typed private file reference trước builder. | `internal/security/{body_limit,ssrf}.go`, `internal/geminiweb/upload.go`, provider wiring, fixtures/tests |
| `P07-T02` | `MED-006..008` | Chỉ nhận structured generated-media facts; validate HTTPS/exact trusted host ở từng redirect, không forward cookie sang untrusted host, enforce MIME/size rồi map base64 canonical media. | `internal/security/media_hosts.go`, `internal/geminiweb/media.go`, runtime mapping, fixtures/tests |

Code-reading exit gate:

- không fetch arbitrary URL do user/model text cung cấp;
- filename không quyết định MIME hoặc trust;
- private media URI không rời `geminiweb`;
- upload/media error không chứa body, URL query secret hoặc credential;
- non-stream và stream dùng cùng guard.

## 13. Phase 8 — Tool emulation opt-in

Mục tiêu: giữ tool emulation là prompt-layer parser nghiêm ngặt, không phải tool
runtime hoặc inference path khác.

| Task | Requirement | Công việc bắt buộc | Owned code/test |
|---|---|---|---|
| `P08-T01` | `TOOL-001..006` | Validate unique declarations và bounded JSON schema; tạo request-local nonce/allowlist; encode strict envelope; parser chỉ chấp nhận đúng một envelope hợp lệ từ real upstream cumulative stream. | domain tool contract, `internal/geminiweb/{tool_emulation,tool_schema,tool_prompt,tool_parser}.go`, tests |
| `P08-T02` | `TOOL-001..006`, `STR-001..003` | Global disabled-by-default và request opt-in kép; propagate immutable tool plan qua same reverse request/retry; map canonical tool part/event; runtime không execute tool. | config/app/runtime/provider wiring, tests |

Loại bỏ hoàn toàn permissive repair, fabricated UUID, fallback `{}`, silent
ignore và text giả tool output từ reference Python.

Code-reading exit gate:

- tools không tạo route/provider/model capability khác;
- malformed/unknown/duplicate/oversize envelope fail closed;
- history tool call/result được encode canonical và không log content;
- streaming tool event chỉ xuất phát từ real reverse delta.

## 14. Phase 9 — Internal API, authentication và health

Mục tiêu: có process thực thi được và bề mặt canonical an toàn để backend gọi.

| Task | Requirement | Công việc bắt buộc | Owned code/test |
|---|---|---|---|
| `P09-T01` | `API-006..008` | Tạo lại `cmd/runtime/main.go`; bind fixed internal listener; request ID, body/time bounds, graceful startup/shutdown; server chỉ wrap canonical handler, không CORS. | `internal/api/internal/server.go`, `internal/app/lifecycle.go`, `internal/app/module.go`, `cmd/runtime/main.go`, tests |
| `P09-T02` | `API-006`, `API-008`, `SEC-001..004` | Load riêng inference/admin token từ secret file; chỉ giữ digest; constant-time compare; reject query token; dev bypass chỉ loopback và explicit config. | `internal/security/service_token.go`, `internal/api/internal/auth.go`, config/app wiring, tests |
| `P09-T03` | `API-006`, `SEC-005` | Models/accounts summaries và refresh/reload admin action chỉ qua `runtime.Service`; không trả cookie/session/build/private index. | runtime service maintenance, `internal/api/internal/{models,accounts}.go`, tests |
| `P09-T04` | health contract, `OBS-003` | Live = process loop hoạt động; ready = active protocol profile hợp lệ và ít nhất một bound reverse account usable; providers route chỉ báo fixed engine. | `internal/geminiweb/health.go`, runtime readiness, `internal/api/internal/health.go`, tests |

### Cổng tích hợp backend của Phase 9

Route set phải giữ đúng canonical schema hiện tại:

- `POST /internal/v1/generate`;
- `POST /internal/v1/generate/stream`;
- `POST /internal/v1/cancel`;
- `GET /internal/v1/models`;
- `GET /internal/v1/accounts`;
- `GET /internal/v1/health/live`;
- `GET /internal/v1/health/ready`;
- `GET /internal/v1/providers`;
- các route admin refresh/reload đã được canonical contract quy định.

Tạo một backend-style HTTP integration harness trong `tests/integration` dùng
OpenAPI canonical, service token và SSE parser. Harness không là SDK production
mới, không thêm compatibility DTO và không chứa credential Gemini Web.

Code-reading exit gate:

- `cmd/runtime` nối config -> app module -> canonical server -> graceful close;
- mọi inference/admin route bị chặn đúng scope token;
- backend-style harness chỉ nhìn canonical JSON/SSE;
- readiness không báo ready khi profile sai hoặc không có usable account;
- API package không import private protocol package hoặc dựng HTTP upstream.

## 15. Phase 10 — Observability và operations

| Task | Requirement | Công việc bắt buộc | Owned code/test/doc |
|---|---|---|---|
| `P10-T01` | `OBS-001..003`, `SEC-005..008` | Typed structured logging với fixed safe fields; request/account/model IDs phải normalized; production không traceback/raw error; log call sites quanh API/runtime/session nhưng không payload. | `internal/observability/{logger,redact,runtime_safety}.go`, call sites, tests |
| `P10-T02` | `OBS-001..003` | Bounded aggregate metrics: request outcome, reverse latency, stream first-record/first-text, account state/cooldown, refresh/rotation, protocol drift, forbidden fallback luôn zero; không dynamic secret label và không tự thêm metrics route. | `internal/observability/metrics.go`, runtime/session/account wiring, tests |
| `P10-T03` | operations/security DoD | Viết runbook startup, token/cookie rotation, account recovery, protocol drift, rollback, diagnostics và backend integration. | `docs/OPERATIONS.md`, `docs/SECURITY-MODEL.md`, `docs/BACKEND-INTEGRATION.md` |

`docs/BACKEND-INTEGRATION.md` tối thiểu phải có:

- config/mount/token ownership giữa backend và runtime;
- startup/readiness handshake;
- canonical request/response ví dụ không có secret;
- SSE parsing, heartbeat comment, terminal event và reconnect prohibition sau
  partial output nếu prefix không được bảo toàn;
- cancellation khi client/backend disconnect;
- conversation ownership: backend lưu toàn bộ history và canonical
  `conversation` state trả về, rồi gửi lại nguyên vẹn ở lượt tiếp theo;
- timeout budget: client < backend < runtime/upstream policy phải được thiết kế
  sao cho cancellation truyền từ ngoài vào trong, không để orphan request;
- error handling theo canonical error code; không retry mù lỗi validation,
  auth, exact-model miss hoặc protocol changed;
- secret redaction và cấm truyền Gemini credential qua backend request.

Code-reading exit gate:

- mọi log/metric call site dùng safe typed facts;
- runbook không hướng operator sang official API/browser fallback;
- backend documentation khớp OpenAPI và không tạo contract thứ hai.

## 16. Phase 11 — Deployment và network enforcement

| Task | Requirement | Công việc bắt buộc | Owned file/test |
|---|---|---|---|
| `P11-T01` | Production DoD | Multi-stage minimal image, non-root, read-only filesystem, bounded resources, private listener, secret-by-file, no credential trong layer/env/log; Compose có backend/runtime private network. | `Dockerfile`, `.dockerignore`, `compose.yml`, `deploy/docker/**`, deployment tests |
| `P11-T02` | `REV-008`, `SEC-009..010` | Default deny; backend chỉ đi được đến Runtime API và DNS cần thiết; backend không đi trực tiếp đến Gemini; runtime egress chỉ DNS + exact reverse/upload/trusted-media allowlist; official endpoints denied. | Kubernetes/Cilium policies, service/deployment docs/tests |
| `P11-T03` | `ADR-004` | Một account không dùng không kiểm soát ở nhiều replica; mặc định one-replica/shard; rollout/lease strategy phải mutually exclusive và giữ account-local semaphore/session. | deployment, PDB/strategy, runbook/tests |

Staging topology bắt buộc:

```text
Client -> Backend -> private Runtime Service -> approved reverse/upload/media hosts
                 X-> direct Gemini egress
          Runtime X-> official API/browser endpoints
Public network X-> Runtime Service
```

Code-reading exit gate:

- image chỉ chạy `cmd/runtime` binary;
- runtime không public port/Ingress/LoadBalancer;
- policy selector thực sự match backend/runtime pod labels;
- secret volume và writable temp paths được khai báo tối thiểu;
- manifests render về cùng config/engine, không có alternate provider.

## 17. Pre-Phase-12 integration audit

Trước khi chạy bất kỳ test/build nào, đọc xuyên suốt một lần và ghi evidence
vào workbench cho cả hai đường:

```text
non-stream route
  -> auth -> strict decode -> runtime.Generate
  -> account selector -> limiter -> model resolver
  -> account-bound GeminiWebReverseProvider
  -> upload/tool plan -> reverse transport -> builder -> decoder/media
  -> canonical response

stream route
  -> auth -> strict decode -> runtime.Stream + cancel registry
  -> account selector -> limiter -> model resolver
  -> account-bound GeminiWebReverseProvider.Stream
  -> upstream byte framing -> wrb.fr -> cumulative state -> exact delta
  -> canonical event validation -> flushed SSE -> one terminal
```

Audit phải chứng minh:

- tất cả constructor dependency đều được dùng trong production;
- không nil/no-op/fake success/placeholders/unused component;
- mọi return path release limiter và unregister cancellation;
- retries giữ đúng account/model/conversation/prefix constraints;
- errors không mang raw body/secret;
- package imports tuân thủ boundary;
- `.gitignore` không che production file vừa tạo.

Nếu route-to-transport path không đọc nối liền được, không được vào Phase 12.

## 18. Phase 12 — Verification, live smoke, audit và release

Phase 12 chạy trên một clean candidate commit duy nhất. Ghi command, timestamp,
tool version, exit code và commit hash; không ghi credential/output nhạy cảm.

### `P12-T01` — Test matrix completion

Thứ tự chạy:

1. xác nhận `git status`, gitlinks/submodules và production files tracked;
2. forbidden dependency/import scanner;
3. forbidden host/official endpoint scanner;
4. `gofmt -l` trên owned Go files và `git diff --check`;
5. `go vet ./...`;
6. focused package tests theo Phase 2 -> Phase 11;
7. `go test ./internal/... -count=1`;
8. `go test ./tests/contract/... -count=1`;
9. `go test ./tests/integration/... -count=1`;
10. `go test ./tests/security/... -count=1`;
11. `go test ./tests/reverse_only/... -count=1`;
12. `go test ./tests/deployment/... -count=1` nếu package tách riêng;
13. `go test ./... -count=1`;
14. `go build ./cmd/runtime` và `go build ./...`;
15. `docker compose -f compose.yml config`;
16. `kubectl kustomize deploy/kubernetes`;
17. `git diff --check` lần cuối.

Nếu bất kỳ bước nào fail, dừng matrix, chuyển task liên quan về
`in_progress`, sửa đúng phase ownership, rồi chạy lại từ focused test đến full
matrix. Không skip/weakening test để tạo pass.

### Test case bắt buộc bổ sung cho checkout phục hồi

- clean Git checkout có đủ `internal/runtime` và `cmd/runtime`;
- exact model miss không gọi transport;
- static/default/first model không được chọn;
- API DTO/metadata reject cookie/session/token/provider fields;
- one request gọi đúng concrete reverse transport path;
- pre-sticky retry chỉ reverse account eligible; sticky retry không đổi account;
- stream event đến trước upstream completion và từng delta xuất phát từ record;
- malformed stream trả `upstream_protocol_changed`, không non-stream fallback;
- partial retry prefix mismatch fail terminal;
- cancel/disconnect đóng upstream và giải phóng limiter;
- immutable credential/session snapshot qua concurrent reload;
- untrusted media redirect không nhận cookie;
- tool malformed/repair/fabricated output bị reject và tool không được execute;
- logs/errors/metrics không chứa canary secret, prompt hoặc raw body;
- backend-style harness pass generate, stream, cancel, models/accounts/health,
  refresh/reload scope và conversation continuation;
- official SDK/host, browser dependency và provider selector bị scanner/test
  chặn.

### `P12-T02` — Authorized live smoke

Chỉ chạy khi operator đặt explicit live flag và provision credential qua secret
file. Không in credential, prompt hoặc raw answer.

Live sequence:

1. bootstrap account và dynamic model discovery;
2. ready transition;
3. exact-model non-stream generation;
4. policy-alias generation;
5. true stream chứng minh event đến khi upstream body còn mở;
6. cancellation và client disconnect;
7. conversation continuation cùng sticky account;
8. bounded upload và generated media nếu account/model hỗ trợ;
9. credential reload/refresh với in-flight snapshot retention;
10. expired/rate-limited credential health/cooldown behavior;
11. protocol malformed fixture remains fail-closed.

Không có credential/quyền thì giữ `P12-T02=blocked`; không thay bằng mock.

### `P12-T03` — Source inheritance audit

- materialize hai reference đúng pinned commit;
- đối chiếu từng inherited behavior với direct source/function;
- đối chiếu license/NOTICE;
- chứng minh excluded behavior không xuất hiện trong production;
- chứng minh mọi private index có named profile + fixture-backed test.

### `P12-T04` — Reverse-only và staging network audit

- `REV-001..012` có test/evidence cụ thể;
- chạy backend pod -> runtime positive connectivity;
- public/unselected pod -> runtime negative connectivity;
- backend pod -> Gemini direct negative connectivity;
- runtime pod -> approved reverse/upload/media positive connectivity;
- runtime pod -> official/other egress negative connectivity;
- verify DNS/redirect behavior không mở wildcard bypass;
- xác nhận runtime luôn báo `engine=gemini_web_reverse`.

Thiếu cluster/Cilium authorization thì task giữ `implemented_unverified` hoặc
`blocked`, không tuyên bố production-ready.

### `P12-T05` — Release candidate

1. Build immutable image từ candidate commit.
2. Scan vulnerabilities theo policy, tạo SBOM và ghi image digest.
3. Deploy staging với secret riêng, chạy full backend integration/live smoke.
4. Chạy graceful restart và account/session recovery scenario.
5. Chạy rollback về digest trước, xác nhận backend phục hồi.
6. Chốt implementation report: version, commit/tag, protocol profile,
   requirement coverage, source inheritance, test/live/network evidence,
   limitations, deploy và rollback instructions.

Release chỉ đạt `verified` khi image, staging, network, live smoke và rollback
đều có evidence trên cùng release candidate.

## 19. Backend integration contract và acceptance sequence

### 19.1. Ownership

| Thành phần | Sở hữu | Không được sở hữu |
|---|---|---|
| Backend | user auth/business policy, full message history, canonical conversation state, Runtime service token, client disconnect propagation | Gemini cookie/session, private protocol, provider/model fallback |
| Runtime | operator credential snapshots, accounts/session/model registry, reverse transport, canonical mapping, request cancellation | end-user auth, business conversation database, tool execution |
| `geminiweb` | host/auth/private profile/upload/media mechanics | canonical HTTP route và backend DTO |

### 19.2. Startup handshake

1. Operator mount config, account credential files và inference/admin token files.
2. Runtime validate config/reverse-only invariants trước listener readiness.
3. Runtime bootstrap account/session/model registry.
4. Backend poll live để biết process, rồi ready với bounded backoff.
5. Backend chỉ nhận traffic inference khi ready thành công; khi ready mất, backend
   trả service-unavailable theo policy, không gọi Gemini trực tiếp.

### 19.3. Request lifecycle

1. Backend tạo unique `request_id` và canonical request.
2. Backend gửi inference token ở header canonical; không gửi credential Gemini.
3. Non-stream backend dùng response/error canonical nguyên dạng engine/model/
   account/conversation facts cần thiết.
4. Stream backend parse SSE `data` events, bỏ qua comment heartbeat, kiểm tra
   sequence và dừng sau đúng một terminal event.
5. Client disconnect làm backend cancel upstream HTTP request; explicit cancel
   dùng canonical cancel route và đúng request ownership.
6. Backend lưu response conversation state cùng history; lượt sau gửi lại
   canonical state, không tự dựng private IDs.
7. Retry ở backend chỉ áp dụng transport failure trước khi nhận output và theo
   idempotency policy đã tài liệu hóa; không retry stream sau partial output.

### 19.4. Acceptance sequence từ backend

Một staging backend thật phải chạy pass theo thứ tự:

1. unauthorized generate bị reject;
2. inference token không gọi được admin route;
3. live và ready trả canonical fixed-engine state;
4. models/accounts không lộ secret/private protocol;
5. exact-model non-stream trả đúng requested/resolved model và account;
6. policy model chọn deterministic eligible binding;
7. stream có lifecycle/sequence/flush/terminal hợp lệ;
8. cancel và disconnect không để active request/leaked limiter;
9. conversation turn 2 giữ sticky account và continuation đúng;
10. upload/media pass guard hoặc trả canonical unsupported/error;
11. admin refresh/reload cần admin token và giữ in-flight snapshot;
12. runtime unavailable không kích hoạt bất kỳ official/browser fallback nào.

## 20. Rủi ro và luật dừng

| Rủi ro | Phát hiện | Xử lý bắt buộc |
|---|---|---|
| Upstream đổi protocol | parser/profile fixture hoặc live smoke fail | trả `upstream_protocol_changed`, cooldown/health update, dừng release; không đoán index |
| Credential hết hạn | typed auth/bootstrap failure | refresh/rotate operator-provisioned snapshot theo policy; không hỏi cookie từ user request |
| Model biến mất | exact lookup/refresh miss | `model_not_available`; policy alias mới được chọn model khác |
| Rate limit/account lỗi | typed reverse status | bounded cooldown/backoff; pre-sticky có thể đổi eligible reverse account, sticky không đổi |
| Stream đứt sau partial | EOF/error sau delta | same-account/model retry với exact prefix guard hoặc terminal failure |
| Media redirect/SSRF | host/IP/MIME/size validation fail | reject trước authenticated follow; không forward cookie |
| Backend disconnect | request context done | cancel upstream, close body, unregister request, release limiter |
| Shared account nhiều replica | deployment/session conflict | giữ one shard/replica hoặc approved lease; không scale tự do |
| Contract cần đổi | implementation không fit canonical DTO | ghi proposal và dừng; không sửa route/schema ngay |
| Docker/staging/live authority thiếu | external gate unavailable | giữ `blocked`; không hạ acceptance criteria |

## 21. Definition of Done cuối

Chỉ kết luận hệ thống hoạt động ổn định và backend-ready khi đủ toàn bộ:

- repository recovery gate pass và clean clone tái lập được;
- Phase 2 đến Phase 11 đều `implemented_unverified` trước verification, sau đó
  được Phase 12 nâng thành `verified` bằng test thực;
- full route-to-reverse code-reading audit không có đứt đoạn;
- full Go test/build/scanner matrix pass;
- backend-style local integration pass;
- authorized live Gemini Web smoke pass;
- staging backend-to-runtime connectivity và negative egress tests pass;
- image scan, SBOM, digest, deploy và rollback pass;
- `REV-001..012`, canonical contract, secret redaction và exact-model semantics
  đều có traceable evidence;
- không còn known blocker ảnh hưởng inference, streaming, backend connectivity,
  security hoặc rollback.

Nếu chỉ fixture/local tests pass nhưng thiếu live/staging/container evidence,
kết luận tối đa là `implemented_unverified`; không được gọi production-ready.
