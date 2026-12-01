# Cấu trúc Go đề xuất cho sub2s-payment-service

Cập nhật: 25/11/2026. Đã có 15 migration SQL, model cho 12 module và bước 1: config/bootstrap, pgx pool/transaction, migration runner/baseline, HTTP helpers/middleware và health. Bước 2 đã triển khai security, init-keys/seed, login và client create/list/update/regenerate theo API cũ và auth/ownership; queries users/clients đã generate bằng sqlc. Model vẫn chỉ gồm struct/enum; các domain nghiệp vụ còn lại chưa triển khai. Plan nghiệp vụ và thứ tự làm nằm trong [MODULE_PLAN.md](MODULE_PLAN.md); cách chạy ở [README.md](README.md).

Cấu trúc chọn theo domain giống `services/vendor` bên Rust: mỗi domain gom route, handler, DTO, model, service và repository của nó. Code ứng dụng nằm trong `internal/`, entrypoint nằm trong `cmd/`, toàn bộ test nằm trong `test/` ở root. Đây là cách tổ chức được chọn cho project, dựa trên hướng dẫn [Organizing a Go module — Server project](https://go.dev/doc/modules/layout#server-project); Go không bắt buộc tên các layer bên trong domain.

Một binary chạy HTTP server và webhook workers. Các command migrate, seed, init-keys chạy riêng. Giữ module path `sub2s-payment-service` hiện tại; đổi khi có repository/import path chính thức nếu cần.

## 1. Stack đề xuất

| Phần | Lựa chọn | Vai trò |
|---|---|---|
| HTTP | `net/http`, `github.com/go-chi/chi/v5` | Chi router, middleware chuẩn `net/http`, HTTP server |
| Database | PostgreSQL, `pgx/v5/pgxpool` | Connection pool, transaction, kiểu PostgreSQL hiện tại |
| Query | sqlc với `sql_package: pgx/v5` | Generate typed queries từ SQL; repository từng domain gọi các query này |
| Migration | Goose SQL migrations | Baseline và các thay đổi schema có version |
| Paddle | Official Paddle Go SDK | Adapter tập trung trong `internal/integrations/paddle` |
| Authentication | `golang-jwt/jwt/v5`, `x/crypto/bcrypt`, standard `crypto` | JWT RS256, bcrypt, random credentials, HMAC |
| Log, HTML, test | `log/slog`, `html/template`, `testing`, `httptest` | Logging, checkout page, kiểm thử |

`go.mod` hiện khai báo Go 1.26.8. Khi triển khai phải xác minh toolchain và pin dependencies đồng bộ với Docker/CI. Baseline Paddle đã đối chiếu là v5.2.0; xác minh release/tag trước khi pin, không chọn major chỉ theo nhánh upstream `main`. Tài liệu: [Paddle SDK](https://pkg.go.dev/github.com/PaddleHQ/paddle-go-sdk/v5), [sqlc + pgx](https://docs.sqlc.dev/en/v1.31.1/guides/using-go-and-pgx.html), [Goose](https://github.com/pressly/goose), [JWT](https://github.com/golang-jwt/jwt).

## 2. Cây thư mục đề xuất

```text
sub2s-payment-service/
├── MODULE_PLAN.md
├── PROJECT_STRUCTURE.md
├── go.mod
├── go.sum                           # Dependency checksums do Go quản lý
├── Makefile
├── Dockerfile
├── compose.yaml
├── .dockerignore
├── .gitignore
├── .env.example
├── sqlc.yaml
│
├── cmd/
│   ├── api/main.go                   # Chạy HTTP server + workers
│   ├── migrate/main.go               # Migration và baseline DB cũ
│   ├── seed/main.go                  # Tạo admin có chủ đích
│   └── init-keys/main.go             # Khởi tạo RSA key pair
│
├── internal/
│   ├── app/
│   │   ├── app.go                    # Khởi tạo và inject dependencies
│   │   └── run.go                    # Start/stop HTTP + workers, shutdown
│   ├── config/
│   │   ├── config.go                # Env và validation theo command
│   │   ├── http.go                  # HTTP server config/timeouts, header limit, error log
│   │   └── router.go                # Gom route các domain và middleware chung
│   ├── database/
│   │   ├── pool.go                   # pgxpool, connect/ping/close
│   │   ├── transaction.go            # Transaction helper dùng bởi repos
│   │   └── sqlc/                     # Generated bởi sqlc; đã có users/clients
│   │       ├── db.go
│   │       ├── models.go
│   │       └── *.sql.go
│   ├── migration/                   # Goose runner, advisory lock, verified legacy baseline
│   │   ├── runner.go
│   │   └── baseline.go
│   ├── identity/
│   │   ├── principal.go              # Actor/client identity trung lập
│   │   └── context.go                # Typed context helpers
│   ├── middleware/
│   │   ├── auth.go                   # Client headers, JWT, role checks
│   │   ├── request_id.go
│   │   ├── logging.go
│   │   ├── recovery.go
│   │   └── cors.go
│   ├── util/                        # Helpers dùng chung giữa các module
│   │   ├── router.go                 # Khởi tạo Chi, HEAD fallback sang GET
│   │   ├── apperror/error.go         # Typed errors không phụ thuộc HTTP
│   │   └── httpx/
│   │       ├── response.go           # Client envelope + legacy dashboard
│   │       ├── decode.go             # JSON decode/HTTP input validation
│   │       └── error.go              # Business error → HTTP response
│   ├── security/
│   │   ├── password.go               # Bcrypt
│   │   ├── credentials.go            # client_/sec_/whsec_ random values
│   │   ├── keys.go                   # RSA PEM load/init
│   │   └── token.go                  # JWT RS256 sign/verify
│   │
│   ├── modules/
│   │   ├── session/                  # Login và cấp session token
│   │   ├── client/                   # Client apps, credentials, ownership
│   │   ├── plan/                     # Catalog, Paddle Product/Price sync
│   │   ├── customer/                 # Customer và external-user mapping
│   │   ├── checkout/                 # Ví dụ một domain đầy đủ
│   │   │   ├── route.go              # Đăng ký checkout routes
│   │   │   ├── handler.go            # Request → service → HTTP response
│   │   │   ├── dto.go                # Request/response JSON structs
│   │   │   ├── model.go              # Business types và trạng thái
│   │   │   ├── service.go            # Checkout use cases
│   │   │   ├── repository.go         # PostgreSQL persistence qua sqlc
│   │   │   ├── provider.go           # Interface Paddle mà checkout cần
│   │   │   ├── page.go               # Hosted checkout page rendering
│   │   │   └── templates/checkout.html
│   │   ├── portal/                   # Customer billing portal
│   │   ├── subscription/
│   │   │   ├── route.go
│   │   │   ├── handler.go
│   │   │   ├── dto.go
│   │   │   ├── model.go
│   │   │   ├── service.go            # Query subscription status
│   │   │   ├── repository.go         # Atomic state + outgoing event writes
│   │   │   ├── sync.go               # Created/updated/canceled use cases
│   │   │   └── mapping.go            # Plan/status/period/trial/cancel mapping
│   │   ├── charge/                   # Usage charge, provider outcome sync
│   │   ├── idempotency/              # Begin/replay/complete/recovery/hash
│   │   ├── paddlewebhook/            # Verify, persist inbound event, dedup
│   │   ├── delivery/                 # Outgoing payload, HMAC, send/retry
│   │   └── health/                   # /health và root verification
│   │
│   ├── integrations/
│   │   └── paddle/
│   │       ├── client.go             # SDK config, sandbox/live, HTTP client
│   │       ├── catalog.go            # Product/Price operations
│   │       ├── customers.go
│   │       ├── transactions.go
│   │       ├── portal.go
│   │       ├── charges.go
│   │       ├── webhooks.go           # SDK verify/unmarshal → typed events
│   │       └── errors.go             # Provider error mapping
│   └── worker/
│       ├── provider_events.go        # Claim inbox, gọi sync use cases
│       └── deliveries.go             # Claim/send/retry outgoing delivery
│
├── queries/                         # SQL nguồn cho sqlc
│   ├── users.sql
│   ├── clients.sql
│   ├── plans.sql
│   ├── customers.sql
│   ├── customer_mappings.sql
│   ├── checkout_sessions.sql
│   ├── subscriptions.sql
│   ├── idempotency.sql
│   ├── provider_events.sql
│   ├── webhook_deliveries.sql
│   └── charges.sql
├── migrations/
│   ├── 00001_create_enums.sql
│   ├── 00002_create_users.sql
│   ├── 00003_create_clients.sql
│   ├── 00004_create_plans.sql
│   ├── 00005_create_customers.sql
│   ├── 00006_create_customer_mappings.sql
│   ├── 00007_create_subscriptions.sql
│   ├── 00008_create_checkout_sessions.sql
│   ├── 00009_create_webhook_deliveries.sql
│   ├── 00010_create_idempotency_records.sql
│   ├── 00011_provider_events.sql
│   ├── 00012_delivery_leases.sql
│   ├── 00013_idempotency_recovery.sql
│   ├── 00014_subscription_event_order.sql
│   ├── 00015_charges.sql
│   └── README.md                     # Mapping schema, cách chạy/test migrations
├── contracts/
│   ├── embed.go                     # Embed contract assets cho server
│   ├── payment-gateway.openapi.json
│   ├── dashboard.openapi.json
│   └── webhook.schema.json
│
├── test/                            # Toàn bộ test của project
│   ├── unit/
│   │   ├── checkout/service_test.go
│   │   ├── subscription/sync_test.go
│   │   ├── charge/service_test.go
│   │   ├── idempotency/service_test.go
│   │   ├── delivery/signature_test.go
│   │   └── security/token_test.go
│   ├── http/
│   │   ├── checkout/handler_test.go
│   │   ├── session/handler_test.go
│   │   └── middleware/auth_test.go
│   ├── integration/
│   │   ├── checkout/repository_test.go
│   │   ├── delivery/lease_test.go
│   │   ├── paddlewebhook/inbox_test.go
│   │   └── migration/upgrade_test.go
│   ├── contract/                    # Schema/response/SDK fixture tests
│   ├── e2e/                         # HTTP flows, Paddle stub, TS/Rust SDK
│   ├── testutil/                    # DB/app setup, fakes, test factories
│   └── testdata/                    # JSON fixtures và fake PEM test keys
└── scripts/
    ├── check-generated.sh
    └── check-contracts.sh
```

Cây liệt kê chi tiết checkout/subscription để minh họa. Cả 12 domain trong `internal/modules/` đều có đủ 6 file khung thống nhất: `route.go`, `handler.go`, `dto.go`, `model.go`, `service.go`, `repository.go`. Các file bổ sung như provider/sync/mapping/page tùy trách nhiệm domain. Test tree minh họa vị trí, các file test khung đều nằm dưới `test/`. Không đặt `*_test.go` trong `internal/`. Bộ migration `00001`–`00010` có đầy đủ Up/Down: một file enum và một file cho mỗi bảng trong 9 bảng hiện tại. Index và foreign key nằm cùng file của bảng. Các file `00011`–`00015` đã có DDL đầy đủ cho inbox, delivery lease, idempotency recovery, event ordering và charges. Cả 15 file đều là migration chạy thật, có Up/Down. Xem [migrations/README.md](migrations/README.md).

`go.sum` do Go quản lý khi thêm dependency; bước 1 đã pin pgx/v5, Goose/v3 và godotenv. SQL được embed qua `migrations/embed.go`; runner nằm trong `internal/migration/`. Đã có API/migrate entrypoints, config, pool/transaction, HTTP helpers/middleware, health handler/routes và Makefile/local PostgreSQL Compose. Đã sinh `internal/database/sqlc/{db.go,models.go,users.sql.go,clients.sql.go}` từ sqlc v1.31.1, dùng bởi repository session/client. Bước 2 có JWT/bcrypt, init-keys/seed, login, client create/list/update/rotation, middleware session/client/admin và owner predicates trong SQL. make generate/check-generated đã hoạt động. Contracts JSON, HTML và phần queries/DTO/handler/service/repository của các domain còn lại vẫn là placeholder. Domain model vẫn chỉ chứa struct/enum, không thêm mapper chung hoặc khôi phục các test mapping đã xoá.

## 3. Cách chia file trong từng domain

| File | Trách nhiệm |
|---|---|
| `route.go` | Register routes và gắn middleware được inject từ bên ngoài |
| `handler.go` | Đọc request, validate input, gọi service, map kết quả thành HTTP response |
| `dto.go` | Request/response structs và JSON tags, tách khỏi DB models |
| `model.go` | Business data types, trạng thái, value types của domain |
| `service.go` | Use cases, business rules, phối hợp repository và provider |
| `repository.go` | PostgreSQL implementation, gọi sqlc, map DB types, atomic persistence |
| `provider.go` | Interface nhỏ cho các thao tác Paddle mà domain thực sự sử dụng |
| `sync.go`, `mapping.go`, `signature.go`, `retry.go` | Tách thêm theo trách nhiệm khi domain có các luồng này |

Tất cả file trong `modules/checkout/` khai báo `package checkout`; file không tạo package/submodule riêng và không cần `mod.rs`. Chọn tên `handler`, không thêm một lớp controller có cùng nhiệm vụ.

Repository interface nhỏ có thể đặt cạnh service trong `service.go`, implementation đặt `repository.go`. Ví dụ `NewService(repo Repository, provider Provider)` và `NewPostgresRepository(...)`. Constructor inject concrete implementation từ `app`; test inject fake. Theo quy ước project đã thống nhất, mọi domain đều có đủ 6 file khung nêu trên; file chưa có trách nhiệm thực tế chỉ khai báo package, không tự thêm endpoint hoặc thao tác DB để lấp file.

Model đã viết trực tiếp trong 12 file `model.go`: 11 struct biểu diễn dữ liệu 11 bảng (Customer và CustomerMapping cùng domain customer), cộng PortalSession và Health cho hai domain không có bảng. Struct dùng JSON tags, nullable scalar dạng con trỏ, JSONB dạng json.RawMessage, TEXT[] dạng []string, INTEGER dạng int32, BIGINT amount dạng int64 và timestamp dạng time.Time. Password/hash/secret, lease token và recovery metadata nhạy cảm dùng json:"-". UserRole nằm trong session; enum/status/effective-from/operation nằm trong domain tương ứng.

Các model chỉ chứa kiểu dữ liệu/constants, không có mapper, ORM hooks hoặc code scan DB. Go zero value không tự nhận SQL default hoặc thực thi DB constraints; validation/defaults thuộc bước service/repository sau. Model dữ liệu lưu trữ cũng không thay thế DTO HTTP hoặc outgoing webhook envelope.

## 4. Quy tắc dependency và transaction

Luồng HTTP: `config router → domain route → handler → service → repository → sqlc/PostgreSQL`; service gọi provider interface khi cần Paddle. `app` inject adapter `integrations/paddle` vào interface này. Worker gọi cùng service/sync use case; không gọi HTTP handler.

- `cmd/` chỉ đọc config và gọi bootstrap/command logic. `app` tạo dependencies, đăng ký module và quản lý lifecycle.
- Helpers dùng chung giữa các module đặt trong `internal/util/`, chia package con theo trách nhiệm như `util/apperror` và `util/httpx`. Không đưa business logic riêng của domain vào util.
- Domain handler dùng helpers `util/httpx`. `config/router.go` gom route các domain qua `chi.Router`; domain không import ngược `config` hoặc `app` để tránh import vòng.
- `database` quản lý pool/transaction/generated query, không chứa repository nghiệp vụ dùng chung. Repository nghiệp vụ nằm ngay trong domain tương ứng.
- DTO HTTP và generated DB models được map tường minh. Service không nhận `http.Request`, SDK structs hoặc `pgx.Tx` trong business API.
- Package domain trong Go vẫn có thể chứa HTTP và DB imports ở các file adapter. Việc tách file thể hiện trách nhiệm, không tạo cách ly dependency ở mức compiler cho từng layer.
- Interface đặt phía sử dụng, đủ nhỏ cho nhu cầu thực tế; không tạo interface cho mọi struct. Paddle adapter import domain types để đáp ứng interface; domain không import ngược adapter.
- Identity trung lập đặt `identity`. Middleware nhận dependency xác thực qua interface/callback, không import module mà route của module đó lại import middleware. `app` nối các dependency này để tránh import vòng.
- Liên domain qua service/interface nhỏ và constructor injection. Tránh chuỗi import hai chiều giữa checkout, customer, plan và subscription. Không tạo một package `models` chung gom tất cả business types.
- Subscription/charge tạo payload typed của delivery; delivery không import ngược subscription/charge. Atomic state change + outgoing event được thực hiện trong repository của use case; không gọi một delivery repository mở connection độc lập giữa transaction đang chạy.
- Inbox/state/outbox có thể cần transaction coordinator hẹp được inject từ `app`. Không giải quyết transaction nhiều domain bằng cách để các service import vòng hoặc chuyền raw DB transaction vào handler.
- Paddle side effects và PostgreSQL không có chung transaction. Plan/checkout/charge cần correlation, trạng thái trung gian và reconcile khi kết quả mạng chưa rõ; không giữ DB transaction khi chờ Paddle/HTTP callback.
- Logger và các client được inject, context đi xuyên handler/service/repository/provider. Không dùng global DB/SDK singleton.

## 5. Quy ước test trong test/

Toàn bộ test và test helpers thuộc `test/` ở root, cùng Go module của ứng dụng; không tạo `go.mod` riêng cho test. Các package ở đây có thể import `sub2s-payment-service/internal/...` vì nằm trong cùng cây cha của `internal`.

- `test/unit/<domain>/`: service/business behavior với fake repository/provider; thêm foundation package tương ứng như security nếu cần.
- `test/http/<domain>/`: handlers/routes/middleware bằng `httptest`.
- `test/integration/<domain>/`: repository với PostgreSQL thật, concurrency, lease/recovery và migration upgrade.
- `test/contract/`: schema/response parity, fixtures của gateway SDK và signature compatibility.
- `test/e2e/`: flow xuyên API/worker và SDK consumers với Paddle stub/sandbox được cấu hình phù hợp.
- `test/testutil/`: helpers/fakes/setup được dùng chung; `test/testdata/` chứa fixture, không dùng key thật.

Test ở thư mục riêng là package riêng, nên gọi qua exported constructors/methods/types của module; không truy cập trực tiếp unexported helper. Test helper nội bộ thông qua observable behavior, không export thêm symbol chỉ để test chọc vào. Test-only code không nằm trong production packages.

Unit/HTTP/contract tests mặc định chạy không cần DB hoặc live network. Các Go integration tests dùng build tag `integration`, E2E dùng tag `e2e`; targets riêng cấp env/setup cần thiết. Dùng `go test -coverpkg=./internal/... ./test/...` để đo coverage code ứng dụng khi test nằm ngoài package.

## 6. Database, events và runtime assets

Giữ 9 bảng hiện tại và ID/constraints: users, clients, plans, customers, customer_mappings, subscriptions, checkout_sessions, webhook_deliveries, idempotency_records. Hai bảng provider_events/charges và lease/recovery/event-order fields đã được viết trong migration 11–15. Schema đầy đủ gồm 11 bảng và 4 enum; xem migrations/README.md về column/constraint và protocol sử dụng.

DB mới chạy baseline rồi additive migrations. DB cũ được kiểm tra schema/constraints trước khi đánh dấu baseline đã áp dụng; không chạy lại DDL tạo bảng, xóa `_prisma_migrations` hoặc suy diễn version history từ tên file. Test cả hai đường bằng DB riêng.

Inbound: raw body → SDK verify → persist inbox unique provider event ID → ACK → worker → transaction cập nhật state + outgoing delivery + hoàn tất inbox. Claim cần lease/recovery và policy event ordering.

Outbound: persist cùng transaction nghiệp vụ → worker claim → gửi HTTP ngoài transaction → ghi kết quả có kiểm tra claim token. Delivery có thể trùng sau crash; retry giữ cùng event ID để consumer dedup. `_checkoutTransactionId` là metadata nội bộ, chỉ ra wire qua checkout headers đã ký.

Contracts được reconcile với service và SDK ở P0. Public operation IDs giữ tương thích; dashboard được document riêng. Contracts/UI và checkout HTML được embed để binary không phụ thuộc working directory.

RSA keys được mount runtime qua config, không commit hoặc bake private key vào image. `init-keys` tạo có chủ đích, không ghi đè; server chỉ load key ổn định. Config tách theo command: migrate cần DB, seed cần DB/admin input, init-keys cần paths, API hiện cần key paths và HTTP config; Paddle config sẽ bổ sung khi triển khai adapter.

## 7. Commands dự kiến

| Command/target | Mục đích |
|---|---|
| `go run ./cmd/api` | Server + workers |
| `go run ./cmd/migrate up` | Áp dụng migration đã review |
| `go run ./cmd/migrate baseline` | Kiểm tra và adopt schema cũ, không chạy baseline DDL |
| `go run ./cmd/seed` | Seed admin; reset password là tùy chọn có chủ đích |
| `go run ./cmd/init-keys` | Tạo key ban đầu, không ghi đè key đang có |
| `make generate` | sqlc generation |
| `make test` | `go test ./test/...` |
| `make test-race` | `go test -race ./test/...` |
| `make test-coverage` | `go test -coverpkg=./internal/... ./test/...` |
| `make test-integration` | `go test -tags=integration ./test/integration/...`, kèm PostgreSQL test |
| `make test-e2e` | Go E2E với tag `e2e` và scripts SDK consumers theo môi trường test |
| `make check-contracts` / `make check-generated` | Contract và generated code checks |
| `make build` | Build binary với toolchain được pin |

Đã chạy được `go run ./cmd/api` và `go run ./cmd/migrate <up|down|status|version|baseline>`; không có entrypoint root riêng. Makefile có run/build, unit/race/coverage/integration test, vet, DB local và migration targets. `seed` và `init-keys` đã chạy được; make generate/check-generated dùng sqlc v1.31.1. E2E và contract checks còn là giao diện dự kiến; make build tạo bốn binary api/migrate/seed/init-keys. SQL được embed trong binary; `.env` đọc từ working directory. Runner/baseline và HTTP lifecycle được kiểm thử trên PostgreSQL tạm; không áp dụng lên database hiện tại.
