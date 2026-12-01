# Plan rewrite centralized-payment-service sang Go

Ngày lập: 23/11/2026. Cập nhật: 25/11/2026. Trạng thái: đã hoàn thành bước 1 và bước 2 tại mục 5.1: nền tảng, security, init-keys/seed, login, client management và auth/ownership. Đã có 15 migration SQL và structs/enums trong model.go của cả 12 module; session/client đã có queries/sqlc/repository/service/handler/routes; các domain nghiệp vụ còn lại là khung.

Mục tiêu là viết lại service bằng Go và Paddle Go SDK, giữ nghiệp vụ và khả năng tích hợp của app con/dashboard. Kiến trúc là một service, một binary chạy HTTP server và webhook worker; PostgreSQL tiếp tục lưu dữ liệu. Code tổ chức theo domain giống vendor trong `internal/modules/`; cả 12 domain thống nhất đủ 6 file khung route/handler/DTO/model/service/repository. File chưa có trách nhiệm thực tế chỉ khai báo package. Toàn bộ test nằm trong `test/` ở root. Cấu trúc package tương ứng nằm trong [PROJECT_STRUCTURE.md](PROJECT_STRUCTURE.md).

Entrypoint API là `cmd/api/main.go`, port mặc định 8099; `GET /health` kiểm tra DB. `cmd/migrate` hỗ trợ up/down/status/version/baseline với SQL embed, Goose version tracking và advisory lock. Baseline kiểm tra schema cũ trước khi adopt versions 1–10; kiểm thử trên DB tạm, không áp dụng thay đổi lên database hiện tại. Config tách API/migrate; đã có response/error/decode helpers, request ID, logging, recovery, timeouts và graceful shutdown. Model cho 12 module chỉ gồm struct/enum/JSON tags: dữ liệu 11 bảng, PortalSession và Health; không thêm mapper chung hoặc khôi phục test mapping đã xoá. Queries users/clients đã được sqlc v1.31.1 generate, repository map DB types sang model; session/client có DTO/service/handler/routes. Các domain còn lại chưa triển khai queries/use cases. Bộ migration Goose 1–10 port 9 bảng/4 enum; 11–15 bổ sung inbox, delivery lease, idempotency recovery, event ordering và charges. Xem [migrations/README.md](migrations/README.md), [PROJECT_STRUCTURE.md](PROJECT_STRUCTURE.md) và [README.md](README.md) để chạy local. Security/auth và seed/init-keys đã triển khai ở bước 2. API load cặp RSA PKCS8/SPKI có sẵn; init-keys không ghi đè, seed không tự reset/promote. JWT RS256 giữ claims/hạn 24 giờ, bcrypt giữ tương thích Node, dashboard giữ legacy envelope. Client update/rotation có owner predicate trong SQL. Đã có unit/HTTP/integration tests cho các hành vi này. CORS, catalog/Paddle và các phase nghiệp vụ còn ở các bước tiếp theo. Không thêm payment provider, microservice, Redis hay message broker vào phạm vi rewrite.

## 1. Nguồn đối chiếu và nguyên tắc tương thích

| Nguồn | Dùng để đối chiếu |
|---|---|
| `../centralized-payment-service/src/routes/v1/` | Route thực tế, auth, input/output, nghiệp vụ hiện tại |
| `../centralized-payment-service/src/lib/` và `src/plugins/` | Idempotency, subscription sync, chữ ký, dispatcher, auth |
| `../centralized-payment-service/prisma/schema.prisma` và `prisma/migrations/` | 9 bảng hiện tại, enum, constraint, lịch sử schema |
| `../centralized-payment-service/contracts/` và `tests/` | API contract, webhook contract, các case regression |
| `../payment-gateway-sdk/contracts/`, `fixtures/`, `tests/e2e/` | Hành vi mà SDK TypeScript/Rust và app tích hợp kỳ vọng |

- Giữ route `/api/v1`, tên field JSON, status code, error code, aliases đang được dùng và operation IDs của client API. Dashboard có response legacy riêng; lập fixture trước khi quyết định chuẩn hóa.
- Giữ bcrypt hash và JWT RS256 cùng claim `userId`, `username`, `role`, hạn 24 giờ. Nếu tiếp tục dùng session cũ, dùng cùng RSA key pair.
- Phân biệt `clients.id` là UUID nội bộ với `clients.client_id` là credential public gửi trên header. Không tráo hai giá trị trong query hoặc Paddle `customData`.
- Mọi lookup theo external user/subscription/plan phải scope theo client đã xác thực. Customer hiện có email unique toàn hệ thống; mapping external user thuộc từng client.
- Webhook JSON dùng Unix milliseconds cho `timestamp`; timestamp trong `X-Payment-Signature` dùng Unix seconds. Ký đúng bytes thực sự gửi đi.
- Giá tiền lưu theo đơn vị nhỏ nhất của currency bằng số nguyên; giữ USD cho charge theo API hiện tại, không tự thêm chuyển đổi tiền tệ.
- Code và contract đang có chỗ lệch nhau. Ghi rõ hành vi chọn giữ/sửa bằng fixture; không lấy toàn bộ code cũ làm đặc tả đúng mặc định.

## 2. Danh sách module cần viết

Các ID dưới đây dùng để theo dõi tiến độ. Module là nhóm trách nhiệm, không bắt buộc mỗi ID thành một package riêng.

| ID | Module / vị trí đề xuất | Công việc và điều kiện hoàn thành | Mapping code hiện tại |
|---|---|---|---|
| M01 | Bootstrap, config — `app`, `config` | Load/validate env; inject dependency; HTTP timeouts; start/stop worker; graceful shutdown; không log secret. Port qua config, giữ `/health` hiện có. | `app.ts`, `server.ts`, `config/env.config.ts` |
| M02 | Database, repository — `database`, repository từng domain | pgx pool, sqlc queries, mapping nullable/UUID/JSON/enum; transaction cho các cập nhật liên quan; query cho 9 bảng gốc và 2 bảng mới provider_events/charges. | `db.ts`, Prisma plugin/schema |
| M03 | HTTP foundation — `config`, `middleware`, `util` | Chi router, JSON decode/validation (`util/httpx`), request ID, response envelope, lỗi chung (`util/apperror`), CORS, access log, recovery. Phân biệt route client và dashboard legacy. | `api-response.ts`, `api-schema.ts`, Fastify schemas, CORS |
| M04 | Security — `security` | Bcrypt compatible dữ liệu cũ; random client/secret/webhook credentials; đọc RSA PEM PKCS8/SPKI, JWT RS256. Init key bằng command riêng; runtime load key ổn định. | `lib/keys.ts`, bcrypt/JWT trong routes |
| M05 | Authentication/authorization — `middleware`, `identity` | Client header auth + active check; session auth; admin role; quyền owner; inject identity vào context. | `auth.plugin.ts`, `admin-auth.plugin.ts`, ownership checks |
| M06 | Login — `modules/session` | Username/password login; JWT 24h, đúng claims và response dashboard. Không thêm register/refresh/logout khi bản cũ chưa có. | `admin.route.ts`: login |
| M07 | Client management — `modules/client` | Create/list/update, regenerate secret; webhook URL/secret, origins, active flag, gán owner; quyền admin/developer như hiện tại. | `admin.route.ts`: client routes |
| M08 | Paddle adapter — `integrations/paddle` | SDK sandbox/live; products/prices/customers/transactions/portal/subscription charges; pagination, timeout/context, typed errors. Xác minh version SDK và method signature trước khi code. | `lib/paddle.ts` và các lời gọi SDK rải trong routes |
| M09 | Plans — `modules/plan` | Public list theo client; dashboard list/create/update/deactivate; Product + Price sync; thay/archive price khi cần. Xác định thứ tự thao tác và xử lý DB lỗi sau khi Paddle đã thành công. | `plan.route.ts` |
| M10 | Customer mapping — `modules/customer` | Lookup theo mapping/email; find-or-create Paddle customer; chống race unique; phục hồi customer ID không tồn tại trong environment hiện tại. Không âm thầm remap hàng loạt dữ liệu. | Helpers và checkout flow trong `purchase-session.route.ts` |
| M11 | Idempotency — `modules/idempotency` | Checkout/portal: request hash, unique key theo client + operation, replay, mismatch/in-progress. Bổ sung expiry và recovery khi crash; charge dùng cơ chế tương tự. Request có kết quả provider chưa rõ phải reconcile trước khi retry tạo mới. | `lib/idempotency.ts` |
| M12 | Checkout — `modules/checkout` | Validate plan/price trước khi sửa customer; resolve customer; tạo transaction với customData; lưu checkout 24h và redirect URLs; trả session URL/transaction ID; idempotent response. | `purchase-session.route.ts`: checkout |
| M13 | Billing portal — `modules/portal` | Resolve customer của client/user; giữ alias `userId` nếu được dùng; tạo portal session; idempotency; trả `portalUrl`. | `purchase-session.route.ts`: portal |
| M14 | Subscription query — `modules/subscription` | Status theo client/external user; giữ lookup delivery và fallback mapping trong bản tương thích; trả `subscription: null` khi không có; đầy đủ plan/period/trial/cancel fields. | `purchase-session.route.ts`: status |
| M15 | Paddle webhook ingress — `modules/paddlewebhook` | Verify raw body bằng SDK trước khi decode; parse typed events; sandbox bypass chỉ khi cấu hình test cho phép; lưu event ID và xử lý duplicate. Chỉ ACK sau khi event đã được lưu bền vững. | `webhook.route.ts`: signature + parsing |
| M16 | Subscription synchronization — `modules/subscription` | Created/updated/canceled; resolve plan từ Paddle Price; upsert subscription, hoàn tất checkout, map statuses/period/trial/cancel. Transaction gồm state + outgoing event; event cũ không ghi đè state mới. | `subscription-sync.ts`, switch trong `webhook.route.ts` |
| M17 | Outgoing webhook — `modules/delivery` | Payload subscription/charge có kiểu rõ ràng; event ID ổn định qua retry; persist delivery trong transaction nghiệp vụ; HMAC v1 và checkout reference headers; timeout 10s, ghi nhận status/attempt. | `webhook-dispatcher.ts`, `webhook-signature.ts` |
| M18 | Background processing — `worker` | Xử lý provider event đã lưu; quét outgoing delivery mỗi 30s; lịch retry 1m/5m/30m/2h, tối đa 5 lần gửi theo bản cũ. Batch có giới hạn, claim/lease chống gửi đồng thời, shutdown có context. | `startWebhookRetryWorker`, xử lý inbound hiện đang synchronous |
| M19 | Usage charge — `modules/charge` | Resolve subscription; amount/description/effective time + snake/camel aliases; gọi SDK charge; lưu charge/correlation thật; idempotency; cập nhật kết quả qua Paddle event. Không tạo transaction ID giả hoặc tự coi request accepted là paid. | `purchase-session.route.ts`: charges |
| M20 | Checkout HTML/root — `modules/checkout`, `modules/health` | `GET /` trả health hoặc Paddle.js checkout khi có `_ptxn`; lookup redirect URLs; sandbox/live client token; `POST /` domain verification. Escape dữ liệu khi render HTML/JS. | Root handlers trong `app.ts` |
| M21 | Schema migration — `migrate`, `migrations` | Baseline schema hiện tại; nâng cấp DB cũ có kiểm chứng; thêm bảng/field phục vụ độ tin cậy; migration command riêng. Không dùng fallback tương đương `db push --accept-data-loss`. | `prisma/migrations/`, `docker-entrypoint.sh` |
| M22 | Admin/key bootstrap — `seed`, `security` | Command seed admin từ env và init RSA keys; chạy lặp an toàn. Seed thông thường không tự reset password admin mỗi lần server restart. | `prisma/seed.ts`, `lib/keys.ts` |
| M23 | Contracts/documentation — `contracts`, `config` | OpenAPI/static Swagger UI tại `/documentation`; đăng ký route trong `config`; request/response/webhook schema; reconcile service với SDK fixtures, nhất là charges và admin API chưa đầy đủ. | Swagger plugin, OpenAPI exporter, `contracts/` |
| M24 | Verification — `test/` theo loại test/domain | Port case nghiệp vụ có giá trị; integration PostgreSQL thật; chữ ký đa ngôn ngữ; HTTP parity; SDK TS/Rust E2E; test concurrency/crash ở idempotency và worker. | `tests/`, SDK fixtures/E2E |
| M25 | Build/deploy — Docker, Compose, Makefile | Build binary, pin toolchain/deps sau khi verify, local DB, env example, mount keys, migration/seed command, CI checks. Giữ process API + worker cùng binary ban đầu. | Dockerfile, Compose, entrypoint, npm scripts |

## 3. Route checklist

| Method | Path | Module / auth |
|---|---|---|
| GET | `/health` | Health hiện có của project Go, không auth |
| GET | `/` | Health/checkout HTML, không client auth |
| POST | `/` | Paddle domain verification |
| POST | `/api/v1/admin/login` | Session, username/password |
| POST | `/api/v1/admin/clients` | Client, session + ownership rules |
| GET | `/api/v1/admin/clients` | Client, session + owner scope |
| PUT | `/api/v1/admin/clients/{id}` | Client, session + owner/admin |
| POST | `/api/v1/admin/clients/{id}/regenerate-key` | Client, session + owner/admin |
| POST | `/api/v1/plans` | Plan, session + owner/admin |
| GET | `/api/v1/admin/plans` | Plan, session + owner scope |
| PUT | `/api/v1/admin/plans/{id}` | Plan, session + owner/admin |
| DELETE | `/api/v1/admin/plans/{id}` | Plan deactivate, session + owner/admin |
| GET | `/api/v1/plans` | Plan, client headers |
| POST | `/api/v1/checkout/session` | Checkout, client headers |
| POST | `/api/v1/portal/session` | Portal, client headers |
| GET | `/api/v1/subscriptions/status` | Subscription, client headers |
| POST | `/api/v1/subscriptions/charges` | Charge, client headers |
| POST | `/api/v1/webhook` | Paddle webhook signature |
| GET | `/documentation` và assets liên quan | API documentation |

## 4. Các điểm cần xử lý khác code cũ

1. **Charge đang báo thành công sai:** code cũ có thể bỏ qua lỗi Paddle, sinh `txn_...` giả và phát `subscription.charge_paid`. SDK fixtures lại dùng `charge.paid` / `charge.payment_failed`, payload phẳng và transaction ID có thể null khi scheduled. Trước M19 phải chọn contract, ghi fixture và xác định cách app con nhận event; chỉ phát paid khi có kết quả thanh toán xác thực. Nếu có consumer cần tên cũ, chọn một cơ chế tương thích có dedup, không phát hai event gây ghi nhận phí hai lần.
2. **Inbound event trùng hoặc sai thứ tự:** thêm unique Paddle event ID, trạng thái xử lý/retry và thời điểm provider event. State change và outgoing delivery phải commit cùng nhau. Event đã nhận bền vững có thể được worker xử lý lại sau lỗi.
3. **Outgoing delivery đồng thời:** dùng claim/lease có thời hạn; không giữ DB transaction trong suốt HTTP request. Delivery là at-least-once, app con dedup theo event ID; lease không tạo bảo đảm exactly-once.
4. **Idempotency đang thiếu recovery:** kiểm thử tương thích canonical hash với implementation JS cũ, kể cả unicode/escaping/numbers; record processing hết lease không đồng nghĩa được phép gọi Paddle lần nữa. Timeout sau provider side effect cần reconcile hoặc trả trạng thái chưa xác định. Nếu không giữ hash tương thích thì phải có chính sách version/drain records cũ cụ thể.
5. **Baseline database:** đối chiếu cả schema Prisma, SQL migrations và schema thực tế khi có DB được cung cấp. Lịch sử có đổi Stripe columns sang Paddle và schema từng được `db push`; không mặc định migration history phản ánh đúng DB. Không suy ra đã có dữ liệu production từ code local.
6. **Đổi sandbox/live:** giữ case phục hồi customer hiện tại; port chỉ chạy với một Paddle environment cho mỗi deployment. Cùng một DB lưu đồng thời sandbox và live cần thiết kế riêng, ngoài phạm vi mặc định.

Các thay đổi schema đề xuất: bảng `provider_events` cho inbox/dedup/retry; bảng `charges` cho charge state và provider correlation; field/index claim lease ở `webhook_deliveries`; field lease/recovery ở `idempotency_records`; metadata thứ tự event trên subscription. Columns/constraints đã được viết trong migration 11–15, theo protocol tại migrations/README.md. Giữ schema gốc ở 1–10 và bổ sung bằng migration additive. Phần SQL đã đầy đủ; provider correlation, locking/recovery protocol và contract mapping vẫn cần được implement trong các module nghiệp vụ tương ứng.

Paddle API call và PostgreSQL transaction không thể commit nguyên tử cùng nhau. M09/M12/M19 phải ghi rõ trạng thái trung gian, dữ liệu correlation và đường phục hồi; không giữ DB transaction khi chờ mạng hoặc tự động retry thao tác tạo tiền khi chưa rõ kết quả.

## 5. Thứ tự thực hiện

### 5.1. Thứ tự module khi viết code

Migration và model là phần đã có. Tiếp theo hoàn thành từng use case theo chiều `SQL queries → sqlc generate → repository + DB row conversion → service → DTO/handler/route → inject trong app → kiểm thử`. Viết query/repository theo nhu cầu của use case, không cần làm toàn bộ repository trước khi bắt đầu service. Domain model, generated DB types và DTO HTTP có trách nhiệm riêng; JSON tags không thay thế mapping database. Row conversion được viết cùng repository khi đã có kiểu sqlc, không thêm mapper chung cho toàn bộ model.

| Bước | Module và thứ tự bên trong | Kết quả / điều kiện hoàn thành |
|---|---|---|
| **1 — Nền tảng chạy ứng dụng** | **M01 config/bootstrap → phần DB pool/transaction của M02 → migration runner M21 → phần lỗi/response/decode/router của M03** | Đọc/validate config theo command; kết nối PostgreSQL, UTC, ping và đóng pool; command migration riêng có version tracking; server mặc định port 8099, `/health`, HTTP timeouts và graceful shutdown. Response/lỗi chung giữ client envelope và hỗ trợ dashboard legacy. Kiểm thử config, HTTP và migration runner trên DB test. Đây là bước đã hoàn thành; chưa bao gồm auth, sqlc queries nghiệp vụ hoặc Paddle adapter. |
| **2 — Security, session và client** | M04 security + M22 init-keys/seed → M06 login → M07 client management → M05 auth/ownership | Tạo/load RSA keys, bcrypt, JWT; login; tạo/list/update/regenerate client; middleware xác thực session/client và phân quyền owner/admin. Đã hoàn thành: queries users/clients + generated sqlc, repository/service/handler/routes và middleware đã inject. Seed mặc định giữ password cũ, không promote developer; chỉ reset với --reset-password. Test bcrypt/JWT Node compatibility, dashboard legacy, owner/admin scope, transfer/rotation/inactive đã qua. Không expose route quản trị khi chưa có auth. |
| **3 — Plans và Paddle catalog** | Phần catalog của M08 → M09 plan | Tạo/đồng bộ Paddle Product/Price, quản lý plan, public list theo client. `GET /api/v1/plans` là use case đọc đầu tiên sau khi có DB và client auth. Có test scope client/owner và lỗi đồng bộ provider. |
| **4 — Customer resolution** | Phần customer của M08 → M10 customer/mapping | Resolve `(client, externalUserId)` thành customer; lookup/create customer Paddle, xử lý unique race và customer sai environment. |
| **5 — Idempotency và checkout** | M11 → phần transaction của M08 → M12 + checkout HTML của M20 | Tạo checkout và lưu session/correlation, URL trả về đúng contract; replay/mismatch/in-progress/recovery. Validate plan trước khi thay đổi customer; không tạo lại transaction khi kết quả provider chưa rõ. |
| **6 — Portal và subscription query** | Phần portal của M08 → M13 → M14 | Portal session và status theo client/user, trả `subscription: null` khi chưa có; giữ alias/response tương thích. Subscription được cập nhật bằng luồng webhook ở bước 7. |
| **7 — Subscription events và callback** | Phần verify/typed events của M08 → M15 ingress → M16 sync + M17 delivery → M18 workers | Verify raw body → lưu inbox → ACK → worker transaction cập nhật subscription/checkout + lưu outbox + hoàn tất inbox → worker ký/gửi callback. Kiểm thử duplicate, sai thứ tự, atomicity, lease, retry và shutdown. |
| **8 — Usage charge** | Chốt charge contract M23 → phần charge của M08 → M19, mở rộng M11/M15/M17/M18 | Lưu charge/idempotency/correlation thật; xử lý immediate/scheduled, paid/failed từ kết quả provider đáng tin cậy. Không suy ra paid từ accepted hoặc tạo ID giả. |
| **9 — Hoàn thiện bản thay thế** | M23–M25 và kiểm tra xuyên module | OpenAPI/fixtures, SDK TS/Rust E2E, build/container, hướng dẫn vận hành và review chuyển dịch vụ. |

M08 được triển khai theo capability mà module kế tiếp cần; không cần viết hết Paddle adapter trước catalog. M02 cũng mở rộng queries/repository cùng từng use case. M24 đi cùng mọi bước; M25 bổ sung công cụ build/test khi cần, hoàn thiện ở bước 9. Contract liên quan phải được đối chiếu trước từng use case; riêng charge contract phải chốt trước bước 8. Bước 1 không đồng nghĩa đã hoàn thành toàn bộ P1 vì security/auth/bootstrap admin còn nằm ở bước 2.

### 5.2. Các phase và điều kiện tích hợp

| Phase | Module | Deliverable / điều kiện qua phase |
|---|---|---|
| P0 — Chốt baseline | M08, M23, chuẩn bị M21/M24 | Kiểm kê routes/fixtures; quyết định charge contract; thử SDK bằng mock/sandbox được cấu hình; xác minh charge-to-transaction correlation, typed webhook, error codes; chốt SDK version và schema baseline. Không gửi request tới live để thử. |
| P1 — Nền tảng | M01–M05, M21–M22, khung M25 | Boot server/DB, health, migrations cho DB mới và DB cũ giả lập, bcrypt/JWT/key compatibility, response/validation. Khởi tạo sqlc và test PostgreSQL. |
| P2 — Dashboard và catalog | M06–M10 | Login, quản lý client, plan sync, customer resolution; test admin/owner/client isolation và race tạo customer. |
| P3 — Client API | M11–M14, M20 | Checkout, portal, subscription status, hosted checkout page; replay/mismatch/crash cases; kiểm thử redirect, customer environment và API contract. |
| P4 — Subscription events | M15–M18 | Verify → persist inbox → sync state + persist outgoing delivery → worker gửi. Test duplicate, out-of-order, crash, multi-worker, signature và retry exhaustion. |
| P5 — Charges | M19, mở rộng M11/M15/M17 | Charge persistence/idempotency, scheduled/immediate outcome, correlation thật, paid/failed events theo contract P0; provider timeout không tạo phí trùng. |
| P6 — Hoàn thiện bản thay thế | M23–M25 và kiểm tra toàn bộ | Contract check, TS/Rust SDK E2E, build container, migration upgrade test, hướng dẫn env/keys/commands và checklist chuyển dịch vụ để review. |

Mỗi phase hoàn thành kèm code, migration nếu có và test đúng phần thay đổi. Chưa gắn lịch/ngày công khi P0 chưa giải quyết charge contract và schema thực tế.

## 6. Kiểm chứng và tiêu chí hoàn thành

- Toàn bộ test đặt trong `test/` ở root: `unit/<domain>/`, `http/<domain>/`, `integration/<domain>/`, `contract/`, `e2e/`; helpers ở `test/testutil/`, fixtures ở `test/testdata/`. Không đặt `*_test.go` cạnh code trong `internal/`. Test qua exported API/constructors, không export helper chỉ để phục vụ test.
- Unit test cho status/plan mapping, auth/ownership, validation, idempotency decisions, error mapping và signature fixtures. Handler test bằng `httptest`.
- Integration test PostgreSQL cho unique races, joins scope client, transaction inbox/state/outbox, claim/lease và recovery. Không dùng mock để kết luận locking đúng.
- Dùng lại fixtures từ gateway SDK; đối chiếu JSON theo field/type/nullability, không yêu cầu toàn bộ JSON có cùng thứ tự key. Riêng signature/hash phải kiểm chứng đúng bytes/canonicalization đã chọn.
- Kiểm thử Paddle sandbox cho checkout → subscription event → callback; portal; plan create/update; scheduled/immediate charge và lỗi. Chỉ thực hiện khi bước triển khai có credentials sandbox phù hợp.
- CI dự kiến: `go vet ./...`, `go test ./test/...`, `go test -race ./test/...`, coverage với `-coverpkg=./internal/...`, SQL generation diff và contract checks. PostgreSQL integration tests dùng build tag `integration`, E2E dùng tag `e2e` và targets/setup riêng. Pin tools trước khi dùng trong CI.
- Hoàn thành khi route checklist đủ, app con/SDK và dashboard dùng được, không còn fake paid/transaction ID, duplicate callback có cùng event ID, upgrade DB không mất dữ liệu và container shutdown sạch.
- Trước chuyển dịch vụ: kiểm tra pending idempotency/inbox/deliveries; chỉ một hệ thống được quyền xử lý side effect cho cùng traffic. Có thể đối chiếu read-only; không mirror các request tạo charge/transaction vào cả hai service. Deploy/cutover là bước thực hiện sau khi review bản rewrite.

## 7. Tài liệu kỹ thuật tham khảo

- [Paddle Go SDK: API, typed requests, webhook verifier](https://pkg.go.dev/github.com/PaddleHQ/paddle-go-sdk/v5). Baseline đã đối chiếu là v5.2.0; xác minh release/tag trước khi pin khi triển khai.
- [sqlc với pgx/v5 và pgxpool](https://docs.sqlc.dev/en/v1.31.1/guides/using-go-and-pgx.html).
- [Goose: SQL migrations](https://github.com/pressly/goose).
- [golang-jwt: JWT implementation](https://github.com/golang-jwt/jwt).
