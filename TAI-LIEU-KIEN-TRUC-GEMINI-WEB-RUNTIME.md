# TÀI LIỆU KIẾN TRÚC VÀ KẾ THỪA — GEMINI WEB RUNTIME

> **Mã tài liệu:** `GWR-ARCH-001`  
> **Phiên bản:** `1.0.0`  
> **Ngày lập:** `31/07/2026`  
> **Tài liệu liên quan bắt buộc:** [`PLAN-AI-TRIEN-KHAI-GEMINI-WEB-RUNTIME.md`](./PLAN-AI-TRIEN-KHAI-GEMINI-WEB-RUNTIME.md)  
> **Nguồn kế thừa:**  
> - `ntthanh2603/gemini-web-to-api` — Go  
> - `Sophomoresty/gemini-web2api` — Python  
> **Phạm vi nguồn:** mã nguồn, cấu hình, test, workflow, Docker và cấu trúc dự án; không dùng README làm căn cứ kỹ thuật chính.

---

## 0. Quy ước đọc tài liệu

Tài liệu này là **nguồn sự thật kiến trúc** cho dự án mới. Mọi AI, lập trình viên hoặc công cụ sinh mã phải tuân thủ các mã yêu cầu trong tài liệu này.

Các nhóm mã:

| Tiền tố | Ý nghĩa |
|---|---|
| `REV-*` | Bất biến bắt buộc liên quan đến Gemini Web reverse |
| `SYS-*` | Yêu cầu cấp hệ thống |
| `API-*` | Hợp đồng API nội bộ |
| `ACC-*` | Account, cookie và session |
| `MOD-*` | Model discovery và routing |
| `STR-*` | Streaming |
| `MED-*` | Upload và media |
| `CON-*` | Conversation state |
| `TOOL-*` | Tool calling |
| `SEC-*` | Bảo mật |
| `OBS-*` | Quan sát hệ thống |
| `TST-*` | Test |
| `SRC-*` | Kế thừa từ mã nguồn |
| `ADR-*` | Quyết định kiến trúc |

Trong file plan, mỗi task phải tham chiếu ít nhất một mã yêu cầu ở đây.

---

# PHẦN I — QUYẾT ĐỊNH KIẾN TRÚC BẮT BUỘC

## 1. Tuyên bố dự án

Dự án mới là một **AI Runtime nội bộ chuyên biệt**, chỉ có một nhiệm vụ:

> Nhận request chuẩn hóa từ backend, chuyển request đó thành giao tiếp private protocol của Gemini Web bằng session/cookie do runtime quản lý, giải mã kết quả Gemini Web và trả canonical event stream về backend.

Dự án **không phải**:

- backend ứng dụng;
- frontend/client;
- API gateway công khai;
- dịch vụ đăng nhập người dùng;
- hệ thống billing/quota người dùng;
- hệ thống RAG;
- tool executor;
- wrapper của Gemini API chính thức;
- wrapper của Vertex AI;
- browser automation service;
- multi-provider AI gateway.

## 2. Bất biến reverse-only

### `REV-001` — Chỉ có Gemini Web reverse

Mọi inference phải đi qua private protocol của Gemini Web. Không được thay thế, bổ sung hoặc fallback bằng:

- Gemini Developer API;
- Google AI Studio API;
- Vertex AI;
- Google Gen AI SDK;
- OAuth để gọi API chính thức;
- OpenAI, Anthropic hoặc provider AI khác;
- local model;
- browser automation;
- thao tác DOM;
- Selenium;
- Playwright;
- Chrome DevTools Protocol.

### `REV-002` — Cookie/session web là credential gốc

Runtime phải sử dụng credential phiên Gemini Web do người vận hành sở hữu và cung cấp hợp lệ. Credential có thể gồm:

- full cookie string;
- `__Secure-1PSID`;
- `__Secure-1PSIDTS`;
- `SAPISID`;
- `auth_user`;
- các cookie bổ sung cần thiết cho phiên.

Không được tự tạo, đánh cắp, thu thập từ máy người khác hoặc vượt kiểm soát truy cập.

### `REV-003` — Không có official API fallback

Khi Gemini Web reverse lỗi, runtime phải:

1. retry theo policy;
2. refresh session;
3. rotate cookie nếu logic kế thừa hỗ trợ;
4. chuyển account reverse khác nếu request chưa gắn conversation;
5. trả lỗi rõ ràng.

Runtime **không được** gọi API chính thức để cứu request.

### `REV-004` — Không có anonymous non-reverse route

Nếu một số luồng Gemini Web có thể hoạt động không cookie, chúng vẫn phải dùng endpoint/protocol web reverse. Không được chuyển sang endpoint chính thức.

### `REV-005` — Không browser automation

Runtime chỉ dùng HTTP transport trực tiếp tới các endpoint Gemini Web/private RPC và content upload liên quan. Trình duyệt không được đưa vào runtime dependency.

### `REV-006` — Không provider abstraction mở

Có thể dùng interface nội bộ để test, nhưng production chỉ được đăng ký một implementation:

```text
GeminiWebReverseProvider
```

Không tạo plugin provider hoặc enum chứa `official`, `vertex`, `openai`, `anthropic`, `local`.

### `REV-007` — Chặn dependency bị cấm trong CI

CI phải fail nếu phát hiện dependency hoặc import production liên quan tới:

```text
google.golang.org/genai
cloud.google.com/go/vertexai
generativelanguage.googleapis.com
aiplatform.googleapis.com
playwright
selenium
chromedp
OpenAI provider SDK
Anthropic provider SDK
```

SDK DTO thuần để tương thích dữ liệu cũng không cần trong runtime vì runtime dùng canonical contract riêng.

### `REV-008` — Egress chỉ cho Gemini Web

Ở production, network policy chỉ cho runtime đi tới các host cần thiết cho Gemini Web reverse và media upload. Backend không được phép đi trực tiếp tới các host đó.

### `REV-009` — Runtime contract không lộ provider thay thế

API nội bộ không có trường:

```json
{
  "provider": "..."
}
```

Engine cố định và luôn được báo là:

```json
{
  "engine": "gemini_web_reverse"
}
```

### `REV-010` — Không nhận cookie trong request inference

Cookie không được truyền trong từng request `/generate`. Credential phải được provision qua kênh quản trị riêng hoặc mount secret trước khi runtime khởi động.

### `REV-011` — Không silent model fallback

Nếu backend yêu cầu exact model không tồn tại, runtime trả lỗi. Chỉ alias policy như `auto`, `fast`, `thinking`, `image` mới được phép resolve động.

### `REV-012` — Bất biến phải được kiểm thử

Phải có test và CI gate chứng minh:

- không có official endpoint;
- không có browser dependency;
- request inference thực sự đi qua reverse transport;
- không có fallback provider;
- cookie không xuất hiện trong log;
- engine luôn là `gemini_web_reverse`.

---

# PHẦN II — BỐI CẢNH HỆ THỐNG

## 3. Sơ đồ tổng thể

```text
┌───────────────────────┐
│        Client         │
│ Web / Desktop / CLI   │
└──────────┬────────────┘
           │ Public API / WebSocket / SSE
           ▼
┌───────────────────────┐
│   Application Backend │
│ auth, users, billing, │
│ history, tools, RAG   │
└──────────┬────────────┘
           │ Private canonical runtime API
           │ service token hoặc mTLS
           ▼
┌─────────────────────────────────────┐
│       Gemini Web Runtime            │
│                                     │
│ account/session/model/stream/media  │
│ reverse protocol only               │
└──────────┬──────────────────────────┘
           │ HTTPS private web protocol
           ▼
┌───────────────────────┐
│      Gemini Web       │
│ gemini.google.com     │
│ content-push hosts    │
└───────────────────────┘
```

## 4. Ranh giới trách nhiệm

### 4.1. Client

Client chịu trách nhiệm:

- giao diện;
- thu input;
- hiển thị stream;
- upload tới backend;
- quản lý trải nghiệm người dùng.

Client không biết:

- cookie Gemini;
- session token;
- private RPC payload;
- build label;
- model entitlement thực;
- runtime network address.

### 4.2. Backend ứng dụng

Backend chịu trách nhiệm:

- xác thực và phân quyền người dùng;
- quota, billing và rate limit người dùng;
- lưu lịch sử hội thoại;
- lưu attachment metadata;
- RAG;
- tool execution;
- moderation/business rules;
- chuyển canonical runtime event thành protocol client;
- lưu `runtime_state` để tiếp tục hội thoại.

Backend **không** được:

- tự gọi Gemini Web;
- lưu cookie Gemini nếu runtime có secret store riêng;
- tự build private payload;
- tự parse `wrb.fr`;
- fallback sang API chính thức.

### 4.3. Gemini Web Runtime

Runtime chịu trách nhiệm:

- credential/account store;
- session bootstrap;
- build label/token/session discovery;
- model discovery;
- model resolution;
- private request builder;
- upload;
- true streaming;
- response decoding;
- generated media;
- conversation metadata;
- retry/refresh/cooldown;
- canonical event output;
- health/readiness.

Runtime không chịu trách nhiệm:

- user database;
- billing;
- RAG;
- tool execution;
- public CORS;
- application workflow;
- lưu toàn bộ chat history.

---

# PHẦN III — CHỌN BASE VÀ KẾ THỪA

## 5. Base kỹ thuật

### `ADR-001` — Dùng Go làm base

Dự án mới được viết bằng Go và kế thừa nền kiến trúc từ:

```text
ntthanh2603/gemini-web-to-api
```

Lý do:

- module rõ;
- lifecycle tốt hơn;
- session bootstrap động;
- cookie rotation;
- model discovery;
- upload tổng quát;
- generated media;
- test và Docker non-root.

Không fork nguyên repo rồi giữ toàn bộ API surface. Tạo repo mới và port có kiểm soát.

### `ADR-002` — Runtime API canonical riêng

Không giữ OpenAI/Gemini/Claude public adapters trong runtime. Backend có thể chuyển đổi format nếu cần.

Lợi ích:

- runtime nhỏ;
- không lẫn business adapter;
- giảm coupling;
- stream event thống nhất;
- dễ kiểm thử reverse core;
- ép mọi backend request đi qua một contract duy nhất.

### `ADR-003` — True streaming từ repo Python

Port thuật toán streaming thật của:

```text
Sophomoresty/gemini-web2api
```

sang Go, sau đó mở rộng thành canonical event decoder.

---

## 6. Danh mục kế thừa từ repo Go

| Mã | Thành phần nguồn | Cách dùng trong dự án mới |
|---|---|---|
| `SRC-GO-001` | `internal/modules/providers/gemini_service.go` | Port bootstrap token, build label, session ID, push ID, language và model discovery |
| `SRC-GO-002` | Cookie refresh/rotation trong provider | Port và viết lại lifecycle an toàn bằng `sync.Once`, mutex và context |
| `SRC-GO-003` | `provider_interface.go` | Chỉ lấy các domain type hữu ích; không mở multi-provider |
| `SRC-GO-004` | `gemini_chat_session.go` | Port conversation metadata, bỏ lưu full business history |
| `SRC-GO-005` | `gemini_upload.go` | Port generic upload, thêm limit và MIME policy |
| `SRC-GO-006` | Generated media parser/security | Giữ host allowlist, redirect guard, size limit và authenticated download |
| `SRC-GO-007` | DTO/message conversion | Chọn logic chuyển text, file, inline data thành canonical parts |
| `SRC-GO-008` | Health state | Mở rộng thành per-account liveness/readiness |
| `SRC-GO-009` | Rate/concurrency ideas | Chuyển thành semaphore theo account, không dùng như user billing |
| `SRC-GO-010` | Dockerfile | Giữ multi-stage, non-root, healthcheck |
| `SRC-GO-011` | Unit tests | Port fixture/parser/media tests |
| `SRC-GO-012` | Logging/lifecycle | Dùng Zap/Fx hoặc tương đương, nhưng giảm module thừa |

### Phần repo Go không kế thừa

- OpenAI public controller.
- Gemini public controller.
- Claude public controller.
- Simulated streaming.
- Tool call rỗng fallback.
- CORS public.
- Deep Research application orchestration.
- In-memory interaction task API.
- Chọn `cachedModels[0]`.
- Health luôn trả `ok`.
- Bất kỳ API route dành trực tiếp cho end-user.

---

## 7. Danh mục kế thừa từ repo Python

| Mã | Thành phần nguồn | Cách dùng trong dự án mới |
|---|---|---|
| `SRC-PY-001` | `gemini.py` streaming parser | Port `wrb.fr` stream parsing, cumulative state và delta calculation |
| `SRC-PY-002` | Retry prefix guard | Dùng khi retry sau partial stream |
| `SRC-PY-003` | `auth_user` và `/u/{index}` | Đưa vào account configuration |
| `SRC-PY-004` | `X-Goog-AuthUser` | Đưa vào reverse transport headers |
| `SRC-PY-005` | Full cookie + `SAPISIDHASH` | Hợp nhất với credential abstraction |
| `SRC-PY-006` | Cookie file mtime reload | Port thành hot reload có atomic snapshot |
| `SRC-PY-007` | Proxy transport | Hỗ trợ proxy theo account |
| `SRC-PY-008` | Thinking override mapping | Giữ ý tưởng policy; `@think=N` chỉ để tương thích nội bộ nếu cần |
| `SRC-PY-009` | Google content conversion | Tham khảo mapping function response và content parts |
| `SRC-PY-010` | Responses mapping | Chỉ tham khảo canonical item/event naming, không mang public endpoint vào runtime |

### Phần repo Python không kế thừa

- `default_model` tĩnh.
- `gemini_bl` tĩnh.
- Static model table làm source of truth.
- Silent fallback.
- Monolithic server.
- Public OpenAI/Gemini API.
- Tool parser dễ nhận raw JSON.
- Base64 truncation.
- Docker root.
- Anonymous public server.
- Config nhận cookie từ request.
- Bất kỳ logic không qua reverse Gemini Web.

---

## 8. Thành phần mới nhưng không thay reverse core

Các thành phần sau là kiến trúc runtime mới. Chúng chỉ bao quanh reverse core, không thay nó:

| Mã | Thành phần mới | Vai trò |
|---|---|---|
| `SRC-NEW-001` | Canonical request/event contract | Giao tiếp backend-runtime |
| `SRC-NEW-002` | Reverse-only policy guard | Chặn provider khác |
| `SRC-NEW-003` | Dynamic capability router | Chọn model reverse đã discover |
| `SRC-NEW-004` | Account pool | Chọn account reverse phù hợp |
| `SRC-NEW-005` | Protocol profile layer | Cô lập index/private fields |
| `SRC-NEW-006` | Service authentication | Bảo vệ API nội bộ |
| `SRC-NEW-007` | Observability | Metrics, readiness, tracing |
| `SRC-NEW-008` | CI forbidden-dependency scan | Ép reverse-only |
| `SRC-NEW-009` | Fixture regression system | Chống upstream protocol drift |
| `SRC-NEW-010` | Egress policy | Ép mọi inference ra Gemini Web từ runtime |

Không thành phần mới nào được phép trở thành inference provider.

---

# PHẦN IV — KIẾN TRÚC MÃ NGUỒN

## 9. Cây thư mục chuẩn

```text
gemini-web-runtime/
├── cmd/
│   └── runtime/
│       └── main.go
├── internal/
│   ├── app/
│   │   ├── module.go
│   │   ├── lifecycle.go
│   │   └── reverse_only_guard.go
│   ├── config/
│   │   ├── config.go
│   │   ├── load.go
│   │   ├── validate.go
│   │   └── forbidden.go
│   ├── domain/
│   │   ├── request.go
│   │   ├── response.go
│   │   ├── event.go
│   │   ├── content.go
│   │   ├── model.go
│   │   ├── account.go
│   │   ├── conversation.go
│   │   └── error.go
│   ├── runtime/
│   │   ├── service.go
│   │   ├── generate.go
│   │   ├── stream.go
│   │   └── cancel.go
│   ├── geminiweb/
│   │   ├── provider.go
│   │   ├── client.go
│   │   ├── transport.go
│   │   ├── bootstrap.go
│   │   ├── session.go
│   │   ├── session_refresh.go
│   │   ├── credential.go
│   │   ├── cookie_store.go
│   │   ├── sapisid.go
│   │   ├── request_builder.go
│   │   ├── response_decoder.go
│   │   ├── stream_decoder.go
│   │   ├── stream_state.go
│   │   ├── upload.go
│   │   ├── media.go
│   │   ├── conversation.go
│   │   └── protocol/
│   │       ├── profile.go
│   │       ├── current.go
│   │       ├── fallback.go
│   │       ├── fields.go
│   │       └── parser.go
│   ├── accounts/
│   │   ├── pool.go
│   │   ├── selector.go
│   │   ├── health.go
│   │   ├── cooldown.go
│   │   └── limiter.go
│   ├── models/
│   │   ├── registry.go
│   │   ├── discovery.go
│   │   ├── capability.go
│   │   ├── resolver.go
│   │   └── scoring.go
│   ├── api/
│   │   └── internal/
│   │       ├── server.go
│   │       ├── auth.go
│   │       ├── routes.go
│   │       ├── generate.go
│   │       ├── stream.go
│   │       ├── models.go
│   │       ├── accounts.go
│   │       ├── health.go
│   │       └── dto/
│   ├── observability/
│   │   ├── logger.go
│   │   ├── metrics.go
│   │   ├── trace.go
│   │   └── redact.go
│   └── security/
│       ├── service_token.go
│       ├── body_limit.go
│       ├── media_hosts.go
│       ├── ssrf.go
│       └── zeroize.go
├── fixtures/
│   ├── bootstrap/
│   ├── stream/
│   ├── response/
│   ├── upload/
│   └── media/
├── tests/
│   ├── contract/
│   ├── integration/
│   ├── reverse_only/
│   └── security/
├── scripts/
│   ├── check-forbidden-deps.sh
│   ├── check-forbidden-hosts.sh
│   └── sanitize-fixture.sh
├── deploy/
│   ├── docker/
│   ├── compose/
│   └── kubernetes/
├── Dockerfile
├── compose.yml
├── go.mod
├── go.sum
├── Makefile
├── .golangci.yml
├── .env.example
└── LICENSE
```

## 10. Quy tắc package

### `SYS-001`

`internal/geminiweb` là package duy nhất được phép biết:

- upstream URL;
- `wrb.fr`;
- anti-XSSI prefix;
- payload index;
- cookie Google;
- build label;
- session token;
- upload protocol.

### `SYS-002`

`internal/api/internal` chỉ biết domain DTO và runtime service.

### `SYS-003`

Không package nào ngoài `geminiweb` được phép tạo raw HTTP request tới Gemini host.

### `SYS-004`

`runtime.Service` phụ thuộc vào một concrete `*geminiweb.Provider` hoặc interface private chỉ có một registration.

### `SYS-005`

Backend-facing DTO không được chứa raw cookie, build label hoặc XSRF token.

---

# PHẦN V — DOMAIN CONTRACT

## 11. Canonical request

```go
type GenerateRequest struct {
    RequestID       string
    AccountPolicy   AccountPolicy
    ModelSelector   ModelSelector
    Input           []Message
    Options         GenerateOptions
    Conversation    *ConversationState
    Metadata        map[string]string
}
```

### Message

```go
type Message struct {
    Role  Role
    Parts []Part
}
```

### Part

```go
type Part struct {
    Type       PartType
    Text       string
    InlineData *InlineData
    FileRef    *FileRef
    ToolCall   *ToolCall
    ToolResult *ToolResult
}
```

### Options

```go
type GenerateOptions struct {
    Stream            bool
    ReasoningEffort   string
    ImageOutput       bool
    Temperature       *float64
    MaxOutputTokens   *int
    AllowEmulatedTool bool
}
```

## 12. Canonical event

```go
type Event struct {
    Sequence    int64
    RequestID   string
    Type        EventType
    TextDelta   string
    ThoughtDelta string
    ToolCall    *ToolCall
    Media       *Media
    Usage       *Usage
    Model       *ResolvedModel
    Conversation *ConversationState
    Error       *RuntimeError
    Metadata    map[string]any
}
```

Event types:

```text
response.started
model.resolved
text.delta
thought.delta
tool_call.detected
media.generated
conversation.updated
usage.updated
response.completed
response.failed
```

### `API-001`

Mọi stream bắt đầu bằng `response.started`.

### `API-002`

Nếu model được resolve động, event `model.resolved` phải xuất hiện trước text đầu tiên.

### `API-003`

Mọi stream kết thúc đúng một trong:

```text
response.completed
response.failed
```

### `API-004`

Mỗi event có sequence tăng đơn điệu.

### `API-005`

Backend có thể cancel bằng disconnect hoặc endpoint cancel.

---

# PHẦN VI — API NỘI BỘ

## 13. Route bắt buộc

```text
POST /internal/v1/generate
POST /internal/v1/generate/stream
POST /internal/v1/requests/{request_id}/cancel

GET  /internal/v1/models
GET  /internal/v1/accounts
GET  /internal/v1/health/live
GET  /internal/v1/health/ready
GET  /internal/v1/health/providers

POST /internal/v1/admin/accounts/{account_id}/refresh
POST /internal/v1/admin/accounts/{account_id}/reload-credentials
```

Runtime không có:

```text
/v1/chat/completions
/v1/responses
/v1beta/models
/anthropic/v1/messages
```

Các adapter này thuộc backend nếu ứng dụng cần.

## 14. Generate non-stream

Request:

```json
{
  "request_id": "req_01",
  "account": {
    "mode": "auto",
    "account_id": ""
  },
  "model": {
    "mode": "policy",
    "value": "thinking"
  },
  "input": [
    {
      "role": "user",
      "parts": [
        {
          "type": "text",
          "text": "Phân tích nội dung"
        }
      ]
    }
  ],
  "options": {
    "stream": false,
    "reasoning_effort": "high",
    "image_output": false
  },
  "conversation": null,
  "metadata": {
    "backend_chat_id": "chat_01"
  }
}
```

Response:

```json
{
  "request_id": "req_01",
  "engine": "gemini_web_reverse",
  "resolved_account_id": "primary",
  "requested_model": "thinking",
  "resolved_model": "gemini-actual-model-id",
  "output": [
    {
      "type": "text",
      "text": "..."
    }
  ],
  "conversation": {
    "account_id": "primary",
    "conversation_id": "...",
    "response_id": "...",
    "choice_id": "...",
    "model_id": "gemini-actual-model-id"
  },
  "usage": {
    "input_tokens": null,
    "output_tokens": null,
    "estimated": true
  }
}
```

## 15. Stream

Content type:

```text
text/event-stream
```

Ví dụ:

```text
event: response.started
data: {"sequence":1,"request_id":"req_01","engine":"gemini_web_reverse"}

event: model.resolved
data: {"sequence":2,"resolved_model":"gemini-actual-model-id","account_id":"primary"}

event: text.delta
data: {"sequence":3,"delta":"Xin"}

event: text.delta
data: {"sequence":4,"delta":" chào"}

event: conversation.updated
data: {"sequence":5,"conversation":{...}}

event: response.completed
data: {"sequence":6,"finish_reason":"stop"}
```

### `API-006`

Service authentication bắt buộc trừ khi bind loopback và explicit development mode.

### `API-007`

Không cho browser origin gọi trực tiếp; CORS mặc định tắt.

### `API-008`

Admin routes dùng credential riêng với inference routes.

---

# PHẦN VII — ACCOUNT, COOKIE VÀ SESSION

## 16. Credential provisioning

Credential không đến từ request inference.

Nguồn hỗ trợ:

1. mounted JSON secret file;
2. environment variable trỏ tới file;
3. OS secret store adapter;
4. Kubernetes Secret mount.

Không khuyến khích đặt cookie trực tiếp trong biến môi trường vì dễ lộ qua process inspection.

Credential schema:

```json
{
  "cookie": "SID=...; SAPISID=...; __Secure-1PSID=...",
  "sapisid": "...",
  "secure_1psid": "...",
  "secure_1psidts": "...",
  "auth_user": "0",
  "proxy": ""
}
```

### `ACC-001`

File secret phải `0600`; thư mục `0700`.

### `ACC-002`

Không log credential.

### `ACC-003`

Credential hot reload phải atomic.

### `ACC-004`

Credential thay đổi không được làm hỏng request đang chạy; snapshot cũ sống tới khi request kết thúc.

## 17. Bootstrap session

Luồng:

```text
load credential snapshot
  → create reverse HTTP client
  → GET Gemini Web bootstrap page
  → parse SNlM0e
  → parse cfb2h/build label
  → parse session ID
  → parse push ID
  → parse language
  → parse model IDs/metadata
  → commit SessionSnapshot atomically
  → account ready
```

`SessionSnapshot`:

```go
type SessionSnapshot struct {
    AccountID     string
    XSRFToken     string
    BuildLabel    string
    SessionID     string
    PushID        string
    Language      string
    Models        []ModelRecord
    CookieVersion string
    CreatedAt     time.Time
    ExpiresAt     time.Time
}
```

### `ACC-005`

Không có `gemini_bl` mặc định.

### `ACC-006`

Build label override chỉ là emergency override, mặc định rỗng và bị ghi log cảnh báo khi dùng.

### `ACC-007`

Session refresh chạy trước TTL và khi upstream trả lỗi xác thực/session.

### `ACC-008`

Rotate cookie dùng logic kế thừa repo Go khi khả dụng.

### `ACC-009`

Nếu refresh thất bại, account chuyển `degraded` rồi `unhealthy`.

## 18. Account pool

Mỗi account có:

- credential snapshot;
- session snapshot;
- model registry;
- health;
- active request count;
- concurrency limit;
- cooldown;
- proxy;
- auth user;
- last error.

Selection policy:

```text
Nếu request có conversation state
  → bắt buộc account cũ

Nếu request chỉ định exact account
  → dùng account đó hoặc trả lỗi

Nếu auto
  → lọc account healthy
  → lọc account có model/capability
  → loại account cooldown/quá tải
  → chọn least-loaded có score cao nhất
```

### `ACC-010`

Không migrate conversation sang account khác.

### `ACC-011`

429/403 phải kích hoạt cooldown có backoff.

### `ACC-012`

Account không healthy không nhận request mới.

---

# PHẦN VIII — MODEL DISCOVERY VÀ ROUTING

## 19. Dynamic model registry

Nguồn model theo ưu tiên:

1. structured metadata từ bootstrap;
2. model ID trích từ HTML/JS bootstrap;
3. last-known-good snapshot chưa hết TTL;
4. capability probe nhẹ trên Gemini Web reverse.

Không có static table làm source of truth.

`ModelRecord`:

```go
type ModelRecord struct {
    ID           string
    DisplayName  string
    AccountID    string
    Capabilities CapabilitySet
    Entitled     bool
    Healthy      bool
    Source       string
    DiscoveredAt time.Time
    VerifiedAt   time.Time
}
```

## 20. Selector

Hai loại selector:

```text
exact
policy
```

Exact:

```json
{"mode":"exact","value":"gemini-actual-id"}
```

Policy:

```json
{"mode":"policy","value":"auto"}
```

Policy aliases:

```text
auto
fast
balanced
thinking
image
research
```

### `MOD-001`

Exact model miss phải refresh registry một lần rồi trả `model_not_available`.

### `MOD-002`

Không silent fallback exact model.

### `MOD-003`

Policy selector được phép chọn model động.

### `MOD-004`

Response luôn công khai requested và resolved model.

### `MOD-005`

Không dùng thứ tự HTML làm ưu tiên mặc định.

## 21. Capability inference

Request requirements được suy ra từ:

- có file/image input;
- yêu cầu image output;
- reasoning effort;
- research mode;
- text thường;
- tool mode.

Scoring có thể xét:

- capability match;
- account health;
- latency EWMA;
- error rate;
- concurrency;
- entitlement confidence;
- recent verification.

Capability scoring không được gọi provider ngoài Gemini Web.

---

# PHẦN IX — PRIVATE PROTOCOL VÀ REQUEST BUILDER

## 22. Protocol profile

Các index và field private không được rải rác.

```go
type ProtocolProfile interface {
    Name() string
    BuildRequest(Input) ([]any, error)
    DecodeBootstrap([]byte) (BootstrapData, error)
    DecodeRecord([]byte) ([]CanonicalUpstreamEvent, error)
}
```

Profile gồm:

- field index constants;
- payload templates;
- RPC ID;
- query parameters;
- parser;
- validation;
- fixture version.

### `SYS-006`

Mọi payload index phải có tên constant và test.

### `SYS-007`

Thay profile phải chạy regression fixture cũ.

### `SYS-008`

Không tự động sửa protocol bằng dữ liệu không xác minh.

## 23. Request flow

```text
canonical request
  → validate
  → select account
  → acquire account semaphore
  → resolve model
  → prepare/upload attachments
  → convert conversation metadata
  → build private payload bằng current profile
  → attach XSRF/build/session/auth_user
  → POST Gemini Web private RPC
  → decode stream/response
  → emit canonical events
  → update health/metrics
  → release semaphore
```

---

# PHẦN X — TRUE STREAMING

## 24. Stream decoder

Port logic từ repo Python:

```text
read upstream bytes
  → buffer tới record boundary
  → strip anti-XSSI prefix
  → parse outer record
  → tìm wrb.fr
  → parse inner JSON
  → extract cumulative candidate
  → diff với emitted state
  → emit delta
```

Mở rộng thêm:

- thought delta;
- candidate replacement;
- generated media;
- conversation metadata;
- error record;
- finish reason;
- usage;
- model metadata.

### `STR-001`

Không được mô phỏng stream bằng cách đợi full response rồi chia từ.

### `STR-002`

Time-to-first-event phải phản ánh upstream thực.

### `STR-003`

Client disconnect phải cancel upstream context.

### `STR-004`

Sau khi đã emit partial text, retry chỉ được phép nếu prefix mới trùng hoàn toàn.

### `STR-005`

Prefix mismatch phải fail stream; không nối hai câu trả lời khác nhau.

### `STR-006`

Idle timeout cấu hình riêng.

### `STR-007`

Có heartbeat tùy chọn nhưng heartbeat không tính là model output.

---

# PHẦN XI — CONVERSATION STATE

## 25. Phân chia state

Backend lưu:

- user ID;
- chat ID;
- full messages;
- tool results;
- application metadata;
- attachment metadata.

Runtime state chỉ gồm:

```go
type ConversationState struct {
    AccountID      string
    ConversationID string
    ResponseID     string
    ChoiceID       string
    ModelID        string
    ProfileVersion string
}
```

### `CON-001`

Runtime không cần database hội thoại.

### `CON-002`

Backend gửi state ở request tiếp theo.

### `CON-003`

State phải gắn account.

### `CON-004`

Nếu state không hợp lệ hoặc account hết hiệu lực, trả lỗi rõ; không tự chuyển account.

### `CON-005`

Runtime có thể giữ cache ngắn hạn để tối ưu nhưng backend state là nguồn tiếp tục chính.

---

# PHẦN XII — UPLOAD VÀ GENERATED MEDIA

## 26. Input upload

Runtime nhận:

- inline base64 có giới hạn;
- backend file reference đã materialize qua internal upload flow;
- file bytes từ multipart nội bộ.

Remote URL mặc định từ chối. Nếu bật phải dùng SSRF-safe fetcher.

### `MED-001`

MIME allowlist.

### `MED-002`

Giới hạn số file, kích thước từng file và tổng request.

### `MED-003`

Không cắt base64.

### `MED-004`

Không tin filename.

### `MED-005`

Upload timeout và cancellation theo request.

## 27. Generated media

Giữ logic repo Go:

- parse structured media;
- normalize URL;
- trusted host allowlist;
- redirect validation;
- content type validation;
- response size limit;
- authenticated fetch khi cần;
- URL hoặc base64 output.

### `MED-006`

Không gửi cookie tới untrusted redirect host.

### `MED-007`

Lookalike domain phải bị chặn.

### `MED-008`

Media event có metadata nguồn và kích thước.

---

# PHẦN XIII — TOOL CALLING

## 28. Phạm vi runtime

Hai repo không có structured tool API reverse ổn định; tool calling là prompt emulation.

Runtime chỉ:

1. encode tool declarations vào prompt envelope;
2. parse model output;
3. validate tool name;
4. validate JSON arguments;
5. emit `tool_call.detected`.

Runtime không execute tool.

### `TOOL-001`

Tool mode luôn ghi:

```json
{"tool_call_mode":"emulated"}
```

### `TOOL-002`

Mặc định tắt, backend phải opt-in.

### `TOOL-003`

Không tự tạo `{}` khi parse fail.

### `TOOL-004`

Raw JSON ngoài envelope không được coi là tool call mặc định.

### `TOOL-005`

Validate arguments bằng JSON Schema.

### `TOOL-006`

Backend mới có quyền thực thi.

---

# PHẦN XIV — ERROR, RETRY VÀ HEALTH

## 29. Error taxonomy

```text
invalid_request
authentication_failed
credential_expired
session_bootstrap_failed
session_refresh_failed
model_not_available
account_unavailable
account_overloaded
upstream_rate_limited
upstream_forbidden
upstream_protocol_changed
upstream_timeout
stream_decode_failed
upload_failed
media_fetch_failed
conversation_state_invalid
tool_parse_failed
internal_error
```

Mọi lỗi gồm:

```json
{
  "code": "upstream_protocol_changed",
  "message": "Gemini Web response no longer matches the active protocol profile.",
  "retryable": false,
  "account_id": "primary",
  "request_id": "req_01",
  "engine": "gemini_web_reverse"
}
```

## 30. Retry policy

| Tình huống | Hành vi |
|---|---|
| Network error trước output | Retry exponential backoff |
| Session/XSRF error | Refresh session rồi retry |
| Cookie rotation cần thiết | Rotate rồi bootstrap lại |
| 429 | Cooldown account, có thể chọn account khác nếu chưa sticky |
| 403 | Mark degraded, refresh/rotate; không official fallback |
| Protocol parse error | Không spam retry; mark profile suspect |
| Partial stream | Chỉ retry với prefix guard |
| Client cancel | Không retry |

## 31. Health

```text
/health/live
```

Process còn sống.

```text
/health/ready
```

Ít nhất một account reverse sẵn sàng và protocol profile hợp lệ.

```text
/health/providers
```

Dù tên route là providers để quan sát, chỉ có engine:

```json
{
  "engine": "gemini_web_reverse",
  "status": "ready",
  "accounts": [...]
}
```

---

# PHẦN XV — BẢO MẬT VÀ ÉP KIẾN TRÚC

## 32. Service authentication

### `SEC-001`

Backend gọi runtime bằng service token hoặc mTLS.

### `SEC-002`

Token inference và admin tách riêng.

### `SEC-003`

Constant-time compare.

### `SEC-004`

Không truyền token qua query string.

## 33. Secret handling

### `SEC-005`

Redact headers:

```text
Cookie
Authorization
X-Goog-AuthUser
XSRF
SAPISIDHASH
```

`X-Goog-AuthUser` không phải secret tuyệt đối nhưng vẫn không cần log mặc định.

### `SEC-006`

Không log request/response body mặc định.

### `SEC-007`

Crash dump và debug endpoint phải tắt production.

### `SEC-008`

Credential snapshot không serialize vào metrics/traces.

## 34. Network enforcement

Production khuyến nghị:

```text
Backend egress:
  allow → runtime
  deny  → gemini.google.com
  deny  → generativelanguage.googleapis.com
  deny  → aiplatform.googleapis.com

Runtime egress:
  allow → Gemini Web hosts
  allow → content upload/media hosts cần thiết
  deny  → official Gemini/Vertex endpoints
  deny  → provider AI khác
```

### `SEC-009`

CI kiểm tra forbidden host string.

### `SEC-010`

Deployment manifest có NetworkPolicy hoặc firewall tương đương.

---

# PHẦN XVI — CẤU HÌNH

## 35. Cấu hình tối thiểu

```yaml
runtime:
  engine: gemini_web_reverse
  environment: production
  instance_id: gwr-01

server:
  host: 0.0.0.0
  port: 4982
  read_timeout: 30s
  write_timeout: 0s
  idle_timeout: 90s
  max_body_bytes: 52428800

auth:
  inference_token_file: /run/secrets/runtime-inference-token
  admin_token_file: /run/secrets/runtime-admin-token
  allow_unauthenticated_loopback: false

reverse:
  protocol_profile: auto
  build_label_override: ""
  bootstrap_timeout: 30s
  request_timeout: 180s
  stream_idle_timeout: 60s
  refresh_before_expiry: 5m
  model_registry_ttl: 15m

accounts:
  - id: primary
    enabled: true
    credential_file: /run/secrets/gemini-primary.json
    auth_user: "0"
    proxy: ""
    max_concurrency: 2
  - id: backup
    enabled: false
    credential_file: /run/secrets/gemini-backup.json
    auth_user: "1"
    proxy: ""
    max_concurrency: 1

routing:
  default_policy: auto
  strict_exact_model: true
  refresh_on_model_miss: true
  allow_cross_account_retry_before_stream: true

streaming:
  heartbeat_interval: 15s
  flush_each_event: true

uploads:
  max_files: 10
  max_file_bytes: 20971520
  max_total_bytes: 52428800
  allow_remote_url: false

tools:
  emulation_enabled: false
  require_explicit_request_opt_in: true
  strict_envelope: true

observability:
  log_level: info
  metrics_enabled: true
  tracing_enabled: false
  log_payloads: false
```

### `SYS-009`

`runtime.engine` chỉ chấp nhận `gemini_web_reverse`.

### `SYS-010`

Config có official API key phải bị reject hoặc cảnh báo fail-fast.

Forbidden config keys:

```text
gemini_api_key
google_api_key
vertex_project
vertex_location
openai_api_key
anthropic_api_key
provider
browser_executable
```

---

# PHẦN XVII — OBSERVABILITY

## 36. Metrics

```text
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
```

### `OBS-001`

Label không chứa cookie, prompt hoặc user PII.

### `OBS-002`

Log bắt buộc:

```text
request_id
engine
account_id
requested_model
resolved_model
protocol_profile
stream
status
latency_ms
upstream_attempts
```

### `OBS-003`

Mọi event và error báo `engine=gemini_web_reverse`.

---

# PHẦN XVIII — TEST STRATEGY

## 37. Unit tests

### Bootstrap

- token đầy đủ;
- thiếu token;
- build label đổi;
- multiple model IDs;
- duplicate model;
- invalid HTML;
- auth user path;
- cookie snapshot reload.

### Model

- exact hit;
- exact miss;
- refresh on miss;
- policy auto;
- capability image;
- capability thinking;
- account entitlement khác nhau;
- không chọn `cachedModels[0]`.

### Stream

- record nguyên;
- record split nhiều chunk;
- nhiều record một chunk;
- anti-XSSI;
- cumulative delta;
- candidate rewrite;
- thought delta;
- media xuất hiện muộn;
- error record;
- disconnect;
- prefix mismatch.

### Media

- trusted host;
- malicious lookalike;
- redirect sang untrusted;
- wrong MIME;
- oversized;
- authenticated fetch;
- no-cookie leak.

### Account/session

- rotate success;
- refresh success;
- cooldown;
- semaphore;
- sticky conversation;
- unhealthy exclusion.

## 38. Reverse-only tests

### `TST-REV-001`

Scan code không có official host.

### `TST-REV-002`

Scan `go.mod` không có official SDK hoặc browser automation.

### `TST-REV-003`

Config reject provider khác.

### `TST-REV-004`

Mock transport xác nhận mọi generation gọi `GeminiWebReverseTransport`.

### `TST-REV-005`

Khi reverse provider fail, response là lỗi; không có fallback call.

### `TST-REV-006`

Backend request không thể truyền cookie.

### `TST-REV-007`

Health engine cố định.

### `TST-REV-008`

Deployment egress policy chặn official endpoints.

## 39. Contract tests

- non-stream shape;
- SSE event order;
- cancellation;
- model list;
- account list redaction;
- health;
- admin refresh auth;
- error taxonomy;
- conversation state round-trip;
- generated media event;
- tool emulation metadata.

## 40. Live smoke tests

Chỉ chạy bằng account/credential của người vận hành:

1. bootstrap;
2. list model;
3. generate text;
4. stream;
5. multi-turn;
6. upload;
7. image output nếu account hỗ trợ;
8. refresh;
9. credential reload.

Fixture phải được sanitize trước commit.

---

# PHẦN XIX — DEPLOYMENT

## 41. Docker

- multi-stage;
- non-root;
- read-only root filesystem;
- secret mount;
- tmpfs cho temporary upload;
- healthcheck;
- no Docker socket;
- drop Linux capabilities;
- memory/CPU limit.

## 42. Compose

```text
backend
  → private runtime network
gemini-web-runtime
  → controlled outbound network
```

Runtime port không publish ra host production nếu backend cùng cluster.

## 43. Kubernetes

- Deployment;
- Secret mounts;
- NetworkPolicy;
- PodDisruptionBudget;
- readiness/liveness;
- resource limits;
- topology spread nếu nhiều replica;
- account sharding hoặc leader policy để tránh cùng account bị dùng quá mức.

### `ADR-004` — Không chia sẻ một account không kiểm soát giữa nhiều replica

Mỗi account nên được gán cho một runtime instance hoặc dùng distributed lease. Giai đoạn đầu dùng một replica hoặc static account sharding.

---

# PHẦN XX — ACCEPTANCE CRITERIA CẤP HỆ THỐNG

## 44. Functional Definition of Done

Dự án hoàn thành khi:

- backend gọi được canonical non-stream;
- backend nhận được true SSE stream;
- runtime bootstrap Gemini Web động;
- không cần `gemini_bl` mặc định;
- model discover động;
- policy routing hoạt động;
- exact miss không fallback;
- conversation state round-trip;
- upload và generated media hoạt động;
- multi-account health/cooldown;
- credential reload;
- cancel request;
- runtime chỉ có internal API;
- không có official provider.

## 45. Reverse-only Definition of Done

Bắt buộc tất cả:

- `REV-001` đến `REV-012` pass;
- CI forbidden-dependency pass;
- CI forbidden-host pass;
- integration test chứng minh request đi qua reverse transport;
- config không thể chọn provider khác;
- runtime binary không chứa route public compatibility;
- backend egress policy chặn Gemini hosts;
- runtime egress policy chặn official API hosts;
- tài liệu không mô tả fallback chính thức;
- health báo `gemini_web_reverse`;
- failure reverse trả lỗi, không tự đổi cơ chế.

## 46. Production Definition of Done

- non-root;
- secret mount;
- request limits;
- service auth;
- admin auth;
- redaction;
- metrics;
- readiness;
- cooldown;
- concurrency;
- graceful shutdown;
- disconnect cancellation;
- fixture regression;
- sanitized logs;
- rollback image.

---

# PHẦN XXI — TRACEABILITY KẾ THỪA

## 47. Ma trận chức năng

| Chức năng runtime | Nguồn chính | Phần viết mới |
|---|---|---|
| Bootstrap | Repo Go | Atomic snapshot, profile abstraction |
| Build label discovery | Repo Go | LKG cache và degraded state |
| Cookie rotation | Repo Go | Lifecycle/cooldown |
| Full cookie/SAPISIDHASH | Repo Python | Credential schema chuẩn |
| Hot reload | Repo Python | Atomic versioning |
| `auth_user` | Repo Python | Account pool |
| Proxy | Repo Python | Per-account transport |
| Model discovery | Repo Go | Capability registry/scoring |
| True streaming | Repo Python | Canonical events, media/thought |
| Conversation metadata | Repo Go | Backend-owned state contract |
| Upload | Repo Go | Limits/SSRF/timeout |
| Generated media | Repo Go | Canonical media event |
| Health | Repo Go | Per-account readiness |
| Tool conversion | Cả hai | Strict envelope/schema validation |
| Internal API | Mới | Backend-runtime contract |
| Reverse-only guard | Mới | CI/config/network enforcement |

## 48. Nội dung không được hiểu sai

- Dynamic routing **không** thay reverse; nó chỉ chọn model discover từ Gemini Web.
- Account pool **không** thay reverse; mọi account đều là Gemini Web session.
- Canonical API **không** phải official Gemini API.
- Service token chỉ bảo vệ runtime nội bộ, không xác thực với Google.
- Proxy chỉ là network transport tới Gemini Web.
- Protocol profile chỉ giúp bảo trì private protocol.
- Không có bất kỳ provider dự phòng nào.

---

# PHẦN XXII — ADR TÓM TẮT

## `ADR-001` Go runtime

**Chọn:** Go.  
**Nguồn:** repo Go làm base.  
**Không chọn:** Python server làm base.

## `ADR-002` Canonical internal API

**Chọn:** HTTP JSON + SSE nội bộ.  
**Không chọn:** public OpenAI/Gemini/Claude endpoints trong runtime.

## `ADR-003` True streaming

**Chọn:** port parser Python.  
**Không chọn:** simulated streaming.

## `ADR-004` Account ownership

**Chọn:** runtime quản lý cookie; backend chỉ dùng account ID.  
**Không chọn:** cookie trong inference request.

## `ADR-005` Reverse-only

**Chọn:** private Gemini Web protocol duy nhất.  
**Không chọn:** official API, OAuth provider, browser automation hoặc provider khác.

## `ADR-006` Backend-owned conversation history

**Chọn:** backend giữ full history; runtime trả state upstream.  
**Không chọn:** runtime trở thành chat database.

## `ADR-007` No official fallback

**Chọn:** fail rõ khi reverse không hoạt động.  
**Không chọn:** cứu request bằng API khác.

---

# PHỤ LỤC A — CHECKLIST REVIEW MỌI PR

```text
[ ] PR tham chiếu mã requirement
[ ] Không thêm provider mới
[ ] Không thêm official API SDK
[ ] Không thêm browser automation
[ ] Không thêm official endpoint/host
[ ] Không truyền cookie qua inference DTO
[ ] Không log secret
[ ] Không simulated streaming
[ ] Không silent model fallback
[ ] Có unit test
[ ] Có fixture nếu parser đổi
[ ] Có contract test nếu API đổi
[ ] Có cập nhật file plan/tracking
[ ] Reverse-only CI pass
```

# PHỤ LỤC B — CÁC HOST/CHUỖI CẦN KIỂM SOÁT

Allowlist runtime phải được xác định từ mã reverse thực tế và test fixture. Denylist bắt buộc tối thiểu:

```text
generativelanguage.googleapis.com
aiplatform.googleapis.com
openai.com
api.anthropic.com
```

Dependency denylist tối thiểu:

```text
google.golang.org/genai
cloud.google.com/go/vertexai
github.com/playwright-community/playwright-go
github.com/chromedp/chromedp
selenium
```

# PHỤ LỤC C — LIÊN KẾT VỚI FILE PLAN

File [`PLAN-AI-TRIEN-KHAI-GEMINI-WEB-RUNTIME.md`](./PLAN-AI-TRIEN-KHAI-GEMINI-WEB-RUNTIME.md):

- dùng mã requirement trong tài liệu này;
- chia phase triển khai;
- chỉ rõ file cần tạo;
- chỉ rõ nguồn kế thừa;
- định nghĩa test và exit gate;
- chứa lệnh làm việc dành cho coding AI;
- không được thay đổi các `REV-*` nếu chưa có quyết định kiến trúc mới do chủ dự án phê duyệt.

---

# KẾT LUẬN

Kiến trúc cuối cùng là:

```text
Client
  → Backend
  → Canonical Internal Runtime API
  → GeminiWebReverseProvider
  → Gemini Web private protocol
```

Không có nhánh khác.

```text
NO Gemini API
NO Vertex AI
NO OAuth provider replacement
NO browser automation
NO multi-provider fallback
NO cookie per inference request
```

Mọi cải tiến chỉ được thực hiện **xung quanh** reverse core để tăng độ bền, bảo mật, khả năng quan sát và khả năng vận hành; không được thay đổi bản chất reverse của hệ thống.
