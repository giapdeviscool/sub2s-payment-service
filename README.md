# sub2s-payment-service

Bản Go đang viết lại từ `centralized-payment-service`. Đã có schema/model, nền tảng HTTP/PostgreSQL và bước 2: RSA/bcrypt/JWT, seed admin, login và quản lý client. Catalog và các API thanh toán chưa triển khai. Thứ tự module nằm trong [MODULE_PLAN.md](MODULE_PLAN.md#51-thứ-tự-module-khi-viết-code).

## Chạy local

Chạy cả API và PostgreSQL bằng Docker Compose, không cần cài Go trên host:

```sh
docker compose -f docker-compose.local.yaml up -d --build --wait
# Hoặc: make up
```

Swagger ở `http://localhost:8099/documentation/`; health ở `http://localhost:8099/health`. App đợi DB healthy rồi tạo/kiểm tra RSA key, chạy `migrate up`, sau đó mở API. PostgreSQL và RSA key lưu trong volume riêng, được giữ qua restart/rebuild và `down`. Container app chạy bằng user không phải root.

Không bắt buộc có `.env` để khởi động local. Muốn tạo admin để thử login, copy `.env.example` sang `.env`, điền `ADMIN_PASSWORD` rồi chạy lệnh trên. Khi `ADMIN_PASSWORD` có giá trị, entrypoint chạy seed trước API; seed giữ nguyên mật khẩu admin đã tồn tại. Nếu thêm password sau khi stack đã chạy, chạy lại `make up` để áp dụng cấu hình.

```sh
make logs
make down
# Chạy command quản trị trong container, ví dụ:
docker compose -f docker-compose.local.yaml run --rm app migrate status
docker compose -f docker-compose.local.yaml run --rm app seed --reset-password
```

Compose dùng `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB` cho cả DB và app; app kết nối hostname `db` trên port 5432. `HOST` cấu hình địa chỉ app lắng nghe trong container (mặc định `0.0.0.0`). `PORT` đổi cả port API trong container và port trên host (mặc định 8099), healthcheck dùng cùng port; `POSTGRES_PORT` đổi port DB trên host (54329). Cặp RSA trong Compose nằm ở volume `session_keys`, độc lập với `keys/` trên host. Muốn tái sử dụng key cũ, thay volume mount của app bằng thư mục chứa cặp key tương ứng.

Nếu muốn chạy Go trên host, cần Go 1.26.8; chỉ khởi động PostgreSQL bằng Compose:

```sh
cp .env.example .env
make db-up
go run ./cmd/migrate up
go run ./cmd/init-keys
# Điền ADMIN_PASSWORD trong .env trước khi seed.
go run ./cmd/seed
go run ./cmd/api
```

API mặc định ở `http://localhost:8099`; `GET /health` trả `{"status":"ok"}` khi DB còn kết nối được, 503 khi DB không sẵn sàng. `GET /` giữ thông báo health của service cũ; checkout HTML sẽ bổ sung ở bước checkout. Server dừng có graceful shutdown khi nhận SIGINT/SIGTERM. Binary API không tự chạy migration hoặc seed; khi dùng Compose, entrypoint thực hiện các bước này trước khi chạy binary.

Config đọc `.env` từ working directory, biến môi trường có sẵn được ưu tiên. `DATABASE_URL` bắt buộc cho API/migrate/seed; các timeout nhận Go duration như `10s`, phải dương. API cần cặp RSA key có sẵn qua `SESSION_PRIVATE_KEY_PATH`/`SESSION_PUBLIC_KEY_PATH`, mặc định `keys/private.key` và `keys/public.key`. init-keys không cần DB; migrate không cần admin/RSA/Paddle; seed cần `ADMIN_USERNAME` và `ADMIN_PASSWORD`, không có mật khẩu mặc định. Paddle config sẽ thêm khi triển khai catalog/checkout. Ví dụ config và defaults ở [.env.example](.env.example).

## Security, login và client management

`init-keys` tạo RSA 2048-bit, private key PKCS8 PEM (0600), public key SPKI PEM. Chạy lại chỉ kiểm tra cặp key có sẵn; thiếu một nửa hoặc key không khớp thì báo lỗi, không tự thay key. API chỉ load key, không tự tạo. Muốn giữ session từ service Node cũ, cấu hình cùng key pair thay vì tạo pair mới.

`seed` tạo admin còn thiếu. Chạy lại giữ nguyên password của admin đã tồn tại, không nâng quyền tài khoản developer trùng username. Chỉ reset password khi chạy lệnh riêng:

```sh
go run ./cmd/seed --reset-password
```

Login nhận username/password, trả JWT RS256 có `userId`, `username`, `role`, hạn 24 giờ. Role `client` là developer quản lý ứng dụng, khác với client credential dùng cho API thanh toán. Bcrypt giữ tương thích hash Node; password mới khi seed phải có 1–72 bytes. Không tự truncate password mới.

| Method | Route | Auth / hành vi |
|---|---|---|
| POST | `/api/v1/admin/login` | Username/password, không cần token |
| POST | `/api/v1/admin/clients` | Bearer session; developer tự sở hữu app, admin có thể gán `userId` |
| GET | `/api/v1/admin/clients` | Admin xem tất cả và owner; developer chỉ xem app mình sở hữu |
| PUT | `/api/v1/admin/clients/{id}` | Owner/admin sửa name, webhookUrl, allowedOrigins, isActive; chỉ admin đổi userId |
| POST | `/api/v1/admin/clients/{id}/regenerate-key` | Owner/admin đổi secret; secret cũ mất hiệu lực |

Ví dụ login:

```sh
curl -X POST http://localhost:8099/api/v1/admin/login \
  -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"your-local-password"}'
```

Dashboard giữ envelope legacy `{status,statusCode,message,data}` và header `X-Request-Id`. Client API middleware dùng envelope có thêm `code`/`requestId`. Raw `secretKey` chỉ trả khi create/regenerate; `webhookSecret` chỉ trả khi create. List/update không trả secret/hash. SQL update/rotation kiểm tra owner ngay trong câu lệnh để không ghi nhầm sau khi client vừa đổi chủ. Webhook URL phải là HTTP(S) tuyệt đối; allowedOrigins chỉ chứa origin; optional update fields không nhận null.

Middleware `ClientAuth` đã có cho bước catalog/checkout: nhận `X-Client-Id` (public credential) + `X-Secret-Key`, kiểm tra bcrypt và trạng thái active, inject UUID nội bộ vào context. Chưa có public payment route để gọi middleware này trong production ở bước 2. Chưa thêm endpoint register/refresh/logout hoặc thay đổi quyền qua API.

## Swagger API documentation

Swagger UI ở `http://localhost:8099/documentation/` khi API đang chạy; spec JSON ở `/documentation/doc.json`. Tài liệu hiện gồm `GET /`, `GET /health`, dashboard login và bốn API quản lý client trong bảng trên. Các module thanh toán chưa có route triển khai nên chưa xuất hiện trong Swagger.

Annotation đặt trên handler; metadata và cấu hình BearerAuth ở `cmd/api/main.go`. Sau khi thêm/sửa annotation, sinh lại tài liệu rồi khởi động lại API:

```sh
make swagger
go run ./cmd/api
```

`make swagger` chạy Swag CLI đã pin ở v1.16.6, không cần cài CLI toàn cục. Có thể dùng CLI cùng phiên bản bằng `make swagger SWAG=swag`. Giữ các file sinh ra trong `docs/` để build binary không cần chạy generator. Swagger dùng host/scheme hiện tại của trình duyệt.

Để gọi API quản lý client: chạy login, copy `data.token`, bấm **Authorize** và nhập `Bearer <token>` đầy đủ. API vẫn kiểm tra token và quyền sở hữu như bình thường.

## SQL queries và generation

Giữ sqlc theo plan: SQL users/clients trong `queries/`, code được sinh trong `internal/database/sqlc/`, repository map sang domain model/DTO. Không sửa tay code generated. Cài phiên bản tool đã pin:

```sh
go install github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1
make generate
make check-generated
```

`make check-generated` generate trong thư mục tạm rồi so sánh, không cần Git hoặc ghi đè file generated hiện có. Queries cho các domain còn lại bổ sung cùng use case tiếp theo.

## Migration

```sh
go run ./cmd/migrate status
go run ./cmd/migrate version
go run ./cmd/migrate up
go run ./cmd/migrate down
```

`up` áp dụng các version còn thiếu; `down` rollback đúng một version và có thể xóa dữ liệu của version đó. SQL được embed trong binary; không cần working directory chứa thư mục migrations. Goose theo dõi version và dùng PostgreSQL advisory lock để tránh hai migration runner chạy đồng thời. `status`/`version` có thể khởi tạo bảng metadata version 0.

Với DB Prisma cũ, đối chiếu bằng command riêng trước khi nâng cấp:

```sh
go run ./cmd/migrate baseline
go run ./cmd/migrate up
```

`baseline` chỉ adopt schema tương đương migrations 1–10, so tables/columns/defaults/constraints/indexes/enum và từ chối khi có drift. Command dựng reference trong schema ngẫu nhiên, kiểm tra và ghi version trong cùng transaction; không sửa bảng nghiệp vụ hoặc `_prisma_migrations`. Nó khóa chín bảng trong lúc kiểm tra, cần quyền tạo schema và nên chạy trong maintenance window. Không dùng trên DB đã có Goose history ngoài version 0. Chi tiết tại [migrations/README.md](migrations/README.md).

## Kiểm thử và build

```sh
make test
make test-race
make vet
make build

# Cấp URL tới PostgreSQL test riêng; mỗi test Go tạo và xóa schema ngẫu nhiên.
MIGRATION_TEST_DATABASE_URL='postgres://user:password@localhost/test?sslmode=disable' make test-integration
```

Integration tests skip nếu thiếu cấu hình DB test. Test SQL lifecycle có sẵn cũng cần `psql` local khi dùng URL, hoặc `MIGRATION_TEST_CONTAINER` để chạy psql trong container. Các test runner/pool cần URL. `make build` tạo `bin/api`, `bin/migrate`, `bin/seed` và `bin/init-keys`. Test bước 2 bao gồm bcrypt Node fixtures, JWT Go ↔ Node (cần Node cho subtest này), seed/reset, owner isolation, chuyển chủ, key rotation và inactive client.

Nếu workspace snapshot không có metadata Git và Go báo `error obtaining VCS status`, dùng `GOFLAGS=-buildvcs=false make build`; áp dụng cùng biến này cho `go run` khi cần. Trong Git checkout đầy đủ, dùng commands bình thường.
