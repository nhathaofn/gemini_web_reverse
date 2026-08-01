# Temporary Runtime Client

## Visual HTML client

The browser client is in `runtime-client.html`. The temporary runtime launcher
starts the loopback proxy automatically; it also injects the local service
tokens, so the browser only needs the Gemini cookie:

```powershell
powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\scripts\run-temporary-client.ps1 -Port 4992
```

Open `http://127.0.0.1:4993/`. The proxy serves only the local HTML and
forwards `/runtime/*` to the loopback runtime without logging request bodies.
`serve-html-client.ps1` remains available for manually proxying an already
running runtime.

Đây là client CLI tạm để kiểm thử luồng HTTP hiện tại của Gemini Web Runtime.
Nó nằm ngoài `internal/` và `cmd/runtime/`, không được import vào production và
không thay đổi runtime.

## Luồng được thể hiện

credential handoff → `health/live` → `health/ready` → `health/providers` →
`models`/`accounts` → canonical `generate` hoặc SSE `generate/stream` →
`requests/{id}/cancel` → clear/TTL.

Client gọi đúng các route hiện tại:

- `GET /internal/v1/health/live`
- `GET /internal/v1/health/ready`
- `GET /internal/v1/health/providers`
- `GET /internal/v1/models`
- `GET /internal/v1/accounts`
- `POST /internal/v1/generate`
- `POST /internal/v1/generate/stream`
- `POST /internal/v1/requests/{request_id}/cancel`
- `POST /internal/v1/admin/accounts/{account_id}/temporary-credential`
- `DELETE /internal/v1/admin/accounts/{account_id}/temporary-credential`

## Chạy

Khởi động runtime tạm không cần credential file nền:

```powershell
powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\scripts\run-temporary-client.ps1 -Port 4992
```

Giữ terminal đó mở. Từ terminal thứ hai chạy client:

Open `http://127.0.0.1:4993/`, paste the cookie, and use the visual buttons.

Nếu dùng port khác, thêm `-BaseUrl http://127.0.0.1:<port>` cho mọi lệnh client.

`-Action credential` mở prompt ẩn để nhập cookie; cookie không được truyền qua
command line. Dùng một account đã khai báo riêng, mặc định là `temp-client`.
Account đó phải có trong runtime config và `temporary_client.enabled` phải là
`true`; `scripts/run-temporary-client.ps1` đã tạo sẵn cấu hình local tương ứng.

Có thể dùng `-Model <exact-model-id>` để kiểm thử exact model resolution. Bỏ
`-Model` để dùng policy selector `auto`. Với `-Action cancel`, truyền
`-RequestId <id>` hoặc nhập ID khi được hỏi.

## Credential boundary

Client gửi runtime inference service token cho inference và admin service token
riêng cho credential handoff. Cookie chỉ đi trong body JSON của route handoff
được admin-authenticated; runtime parse và giữ snapshot trong memory theo TTL.
Cookie không đi vào `GenerateRequest`, không được trả về response, log, metric,
trace hoặc ghi xuống file. `clear-credential` khôi phục credential file nền;
nếu file không tồn tại thì xoá snapshot.

Client cũng không gọi official Gemini API, không dùng browser automation và
không tạo provider/fallback riêng. Mọi inference vẫn đi qua
`GeminiWebReverseProvider` của runtime.
