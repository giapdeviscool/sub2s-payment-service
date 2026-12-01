-- Seed with only the original ten migrations applied: upgrades must support
-- legacy subscriptions, queued deliveries and both idempotency states.
INSERT INTO subscriptions (id, customer_id, plan_id, status, paddle_subscription_id, current_period_start, current_period_end)
VALUES ('00000000-0000-4000-8000-000000000052', '00000000-0000-4000-8000-000000000031', '00000000-0000-4000-8000-000000000022', 'active', 'sub_legacy_b', '2026-11-01', '2026-12-01');

INSERT INTO webhook_deliveries (id, event_id, client_id, event_type, payload, next_retry_at)
VALUES ('00000000-0000-4000-8000-000000000073', '00000000-0000-4000-8000-000000000074', '00000000-0000-4000-8000-000000000012', 'subscription.updated', '{"legacy":true}', '2026-11-01');

INSERT INTO idempotency_records (id, client_id, operation, key, request_hash, status, http_status, response, expires_at)
VALUES ('00000000-0000-4000-8000-000000000085', '00000000-0000-4000-8000-000000000012', 'portal', 'cached_portal', repeat('e', 64), 'completed', 200, '{"data":{"portalUrl":"https://example.test/legacy"}}', '2026-12-01');
