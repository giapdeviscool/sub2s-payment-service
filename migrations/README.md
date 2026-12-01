# Database migrations

Bộ migration Goose gồm 15 file SQL đầy đủ Up/Down, chạy theo số thứ tự. `00001`–`00010` port schema hiện tại của [centralized-payment-service](../../centralized-payment-service/prisma/schema.prisma). `00011`–`00015` triển khai phần lưu trữ cần cho webhook inbox/outbox, recovery, event ordering và charges trong [module plan](../MODULE_PLAN.md). Mỗi bảng hoặc thay đổi schema có file riêng.

## Thứ tự và phạm vi

| Version | File | Nội dung |
|---|---|---|
| 1 | `00001_create_enums.sql` | 4 enum hiện có của Prisma |
| 2 | `00002_create_users.sql` | User, bcrypt password, role |
| 3 | `00003_create_clients.sql` | Client credentials, webhook config, owner |
| 4 | `00004_create_plans.sql` | Plan, giá, chu kỳ, trial, metadata, active flag |
| 5 | `00005_create_customers.sql` | Customer email và Paddle Customer ID |
| 6 | `00006_create_customer_mappings.sql` | External user theo từng client |
| 7 | `00007_create_subscriptions.sql` | Subscription, plan/customer và billing state |
| 8 | `00008_create_checkout_sessions.sql` | Transaction, redirects, session expiry |
| 9 | `00009_create_webhook_deliveries.sql` | Outgoing webhook, event ID, retry/delivery state |
| 10 | `00010_create_idempotency_records.sql` | Request hash, key scope, cached response |
| 11 | `00011_provider_events.sql` | Durable inbox, dedup theo environment/event, lease/retry |
| 12 | `00012_delivery_leases.sql` | Outbox lease, source/subject dedup và queue indexes |
| 13 | `00013_idempotency_recovery.sql` | Lease, recovery flag, provider correlation, expiry index |
| 14 | `00014_subscription_event_order.sql` | Provider event watermark với độ chính xác microsecond |
| 15 | `00015_charges.sql` | Durable charges, trạng thái SDK, idempotency và tenant-safe foreign keys |

Sau Up đầy đủ có 11 bảng và 4 enum. Index và foreign key nằm trong migration tạo/đổi bảng tương ứng. File 15 bổ sung hai composite unique constraints cho plans/subscriptions để charge tham chiếu đúng client/plan/customer cùng lúc. Không sửa lại 10 migration đầu khi thêm các phần mở rộng.

## Giữ tương thích schema cũ

9 bảng được port: users, clients, plans, customers, customer_mappings, subscriptions, checkout_sessions, webhook_deliveries, idempotency_records. Giữ tên bảng/column, UUID application-generated, `TIMESTAMP(3)` không timezone, varchar lengths, nullability, unique keys và cascade semantics. Riêng `allowed_origins` giữ `TEXT[]` nullable theo SQL migration Prisma gốc.

`plans.is_active` có trong Prisma schema nhưng không thấy DDL tương ứng trong lịch sử đã đọc; file tạo plans bao gồm field này. Các migration Prisma trước đây đổi Stripe columns sang Paddle; bộ mới tạo thẳng Paddle columns và chỉ tạo subscription-plan foreign key một lần. Đây là kết quả đối chiếu code/schema, chưa phải xác nhận schema database đang chạy thực tế.

Các column thời gian mới cho lease, provider ordering và charges dùng `TIMESTAMPTZ(6)` để không mất timezone/microsecond. Khi đọc/ghi các column `TIMESTAMP(3)` cũ, ứng dụng tiếp tục dùng quy ước UTC; không tự đổi kiểu hoặc dịch dữ liệu lịch sử. `updated_at` có default khi insert, application phải cập nhật khi đổi record; không có trigger tự cập nhật.

## Inbox và outgoing delivery

`provider_events` lưu raw body cùng JSONB đã parse sau khi verify chữ ký. Unique `(environment, event_id)` chống nhận lặp; không yêu cầu client tồn tại ngay khi event tới. Status là `pending`, `processing`, `processed`, `failed`, `ignored`; `failed` có `next_retry_at` thì còn retry, NULL thì dừng. Processing phải có cả lease token/expiry; processed/ignored phải có processed_at, không còn lease hoặc lịch retry.

Worker cần claim atomically bằng short transaction và `FOR UPDATE SKIP LOCKED` hoặc conditional UPDATE phù hợp. Sau khi reclaim lease hết hạn, mọi completion/update phải kiểm tra đúng token và lease còn hiệu lực. HTTP callback chạy ngoài DB transaction. Các constraint/index là nền tảng lưu trữ; migration không tự chạy worker hoặc tạo bảo đảm exactly-once.

Outbox thêm `provider_event_id` tham chiếu UUID inbox và `subject_id` là UUID subscription/charge. Unique `(provider_event_id, client_id, event_type, subject_id)` ngăn tạo trùng callback khi xử lý lại một inbox event, đồng thời cho phép một provider transaction tạo callback cho nhiều charge. Record cũ không có source vẫn hợp lệ, giữ nguyên event ID/payload. Khi xóa inbox hoặc client, foreign key xử lý theo quy tắc SET NULL/CASCADE ghi trong SQL; không có job tự purge lịch sử. Cần giữ inbox đủ lâu để dedup theo retention policy của ứng dụng.

Application phải commit inbox completion, business state và outgoing deliveries trong cùng transaction. Tài liệu tham khảo: [Paddle webhook delivery](https://developer.paddle.com/webhooks/), [PostgreSQL SELECT/locking](https://www.postgresql.org/docs/16/sql-select.html).

## Idempotency và event ordering

File 13 giữ nguyên key/hash/response hiện có. Các record `processing` đã tồn tại được backfill `recovery_required = true`, vì service cũ không ghi nhận request đã tới Paddle hay chưa. Record completed giữ nguyên response. Lease/token mới đều nullable để nâng cấp được record cũ.

Trước một external write mới, application cần persist `recovery_required = true`; chỉ clear sau khi biết/reconcile kết quả. Lease hoặc cache expiry không chứng minh Paddle chưa thu phí. Không xóa record processing chưa rõ kết quả để cho phép retry tạo mới. Completed cache có index expiry riêng; charge còn có durable idempotency key không phụ thuộc TTL của cache chung.

Subscription watermark gồm event ID, environment, occurred_at; cả ba NULL cho dữ liệu cũ hoặc cùng có giá trị cho state đã đồng bộ. Apply event phải dùng conditional UPDATE/row lock và so timestamp provider, không so thời điểm nhận hoặc thứ tự chuỗi event ID. Nếu watermark cũ NULL hoặc hai event khác ID có cùng timestamp, service cần đối soát trạng thái provider theo policy trước khi ghi đè; DDL không tự loại bỏ stale event bằng trigger.

## Charges

Charges lưu UUID nội bộ, client/subscription/plan/customer, external user snapshot, amount nguyên BIGINT, currency, description, effective_from, request hash/key và các Paddle IDs thực. Composite foreign keys bảo đảm client sở hữu plan và subscription có đúng plan/customer đó. Không có foreign key bắt buộc vào external-user mapping vì mapping có thể đổi sau khi charge được tạo; service vẫn phải xác thực external user khi tạo charge.

Status khớp [SDK models](../../payment-gateway-sdk/sdks/typescript/src/models.ts): `processing`, `pending`, `scheduled`, `paid`, `payment_failed`, `creation_failed`. Scheduled có thể chưa có transaction ID. Paid phải có paid_at và transaction ID; payment_failed có failed_at và transaction ID; creation_failed có failed_at. Database không chứng minh một ID là Paddle ID thật: application chỉ được ghi paid/failed từ webhook đã verify hoặc provider reconciliation đáng tin cậy, không tự sinh transaction ID hay suy ra paid từ request accepted.

Một Paddle transaction có thể chứa nhiều charge nên transaction ID không unique. Khi đã xác định được transaction item ID, unique `(environment, transaction_id, transaction_item_id)` ngăn gán cùng line item cho hai charge. `paddle_price_id` và provider watermark hỗ trợ đối soát; cách lấy các ID phụ thuộc response/event thực tế, không được điền ID giả để vượt constraint.

Unique `(client_id, idempotency_key)` của charges giữ hiệu lực trong suốt đời record, kể cả generic idempotency response đã hết TTL. Cùng key khác request hash phải conflict, cùng key cùng request thì resolve charge cũ. Không tái sử dụng key cho một charge khác.

## Chạy và rollback

Runner Go đọc `DATABASE_URL` từ env hoặc `.env`, SQL được embed trong binary. Chạy từ root project:

```sh
go run ./cmd/migrate status
go run ./cmd/migrate version
go run ./cmd/migrate up
go run ./cmd/migrate down
```

Database mới chạy cả 15 file. Với DB Prisma cũ, chạy `go run ./cmd/migrate baseline` trước `up`: runner dựng reference từ 1–10 trong schema ngẫu nhiên, so bảng/cột/default/constraints/indexes/enum và từ chối drift. Baseline khóa chín bảng gốc, cần quyền tạo schema; kiểm tra và ghi version 1–10 trong một transaction rồi xóa reference. Không sửa bảng nghiệp vụ hoặc `_prisma_migrations`; không chạy lại DDL tạo bảng vào schema cũ. Chỉ nhận DB chưa có Goose history ngoài version 0; sau baseline, up áp dụng 11–15. Đây là kiểm tra cấu trúc bảo thủ, không suy diễn tương đương ngữ nghĩa hoặc tự sửa drift. Test mô phỏng upgrade trên schema/data tương đương code cũ, không xác nhận thay cho schema DB thực tế.

Mỗi file có Goose Up/Down và transaction mặc định. `down` rollback một version, thứ tự ngược từ 15 về 1. Down 15 xóa charges; Down 11 xóa inbox; Down 12–14 bỏ metadata mới. Chúng không phục hồi metadata mới đã xóa. Down 11–15 khôi phục cấu trúc gốc của 9 bảng và giữ dữ liệu gốc; Down tiếp các migration tạo bảng sẽ xóa bảng/dữ liệu tương ứng. Không dùng CASCADE để xóa phụ thuộc ngoài migration. [Goose annotations](https://pressly.github.io/goose/documentation/annotations/), [Goose CLI](https://pressly.github.io/goose/documentation/cli-commands/).

`cmd/migrate` đã có up/down/status/version/baseline, timeout/cancellation và PostgreSQL advisory lock dùng chung giữa Goose/baseline. status/version có thể tạo metadata version 0; server API không tự migrate. sqlc generate query code, pgx chạy query/transaction, Goose quản lý schema version. Không dùng `psql -f` trực tiếp cho file migration vì sẽ chạy cả phần Up và Down.

## Kiểm thử

`test/integration/migration/upgrade_test.go` dùng PostgreSQL thật trong schema ngẫu nhiên, cleanup chỉ schema do test tạo. Các fixture nằm trong `test/testdata/migration/`.

Test áp dụng 1–10, seed dữ liệu cũ, áp dụng 11–15; kiểm tra inbox dedup, lease/fencing predicates, outbox subject dedup, idempotency recovery, event-order precision và charge constraints/cross-client isolation. Sau đó rollback riêng 11–15, so fingerprint columns/constraints/indexes của schema gốc và cached response, rollback toàn bộ rồi Up lại 15 file.

Chọn một connection: `MIGRATION_TEST_DATABASE_URL` với psql local, hoặc `MIGRATION_TEST_CONTAINER` để dùng psql trong container PostgreSQL test (user/database postgres).

```sh
go test -tags=integration ./test/integration/migration -count=1 -v
```

Không có test connection thì test skip. Test SQL lifecycle thực thi Up/Down qua psql trong transaction. `runner_test.go` bổ sung kiểm tra Goose version tracking, repeated up, down một version, advisory lock/cancellation, adopt baseline giữ dữ liệu/Prisma history và từ chối drift nguyên tử. Các test runner/pool/app dùng `MIGRATION_TEST_DATABASE_URL`, tự tạo/xóa schema riêng và không cần psql. Nếu host thiếu psql, chạy SQL lifecycle với `MIGRATION_TEST_CONTAINER` riêng, không đặt đồng thời hai biến cho test đó. Worker/service nghiệp vụ chưa triển khai; không có migration nào được áp dụng lên database hiện tại.
