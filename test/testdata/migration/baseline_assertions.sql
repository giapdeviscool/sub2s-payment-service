-- Representative lifecycle: two clients share one customer but isolate plan
-- slugs, external user IDs and idempotency keys. All data is in the test schema.
INSERT INTO users (id, username, password)
VALUES ('00000000-0000-4000-8000-000000000001', 'developer', 'test-hash');

INSERT INTO clients (id, name, client_id, secret_key_hash, webhook_url, webhook_secret, user_id)
VALUES
    ('00000000-0000-4000-8000-000000000011', 'App A', 'client_a', 'hash', 'https://a.example/webhook', 'whsec_a', '00000000-0000-4000-8000-000000000001'),
    ('00000000-0000-4000-8000-000000000012', 'App B', 'client_b', 'hash', 'https://b.example/webhook', 'whsec_b', NULL);

INSERT INTO plans (id, client_id, name, slug, price_amount, currency, interval, paddle_price_id)
VALUES
    ('00000000-0000-4000-8000-000000000021', '00000000-0000-4000-8000-000000000011', 'Pro A', 'pro', 900, 'usd', 'month', 'pri_a'),
    ('00000000-0000-4000-8000-000000000022', '00000000-0000-4000-8000-000000000012', 'Pro B', 'pro', 900, 'usd', 'month', 'pri_b');

INSERT INTO customers (id, email, paddle_customer_id)
VALUES ('00000000-0000-4000-8000-000000000031', 'shared@example.test', 'ctm_shared');

INSERT INTO customer_mappings (id, customer_id, client_id, external_user_id)
VALUES
    ('00000000-0000-4000-8000-000000000041', '00000000-0000-4000-8000-000000000031', '00000000-0000-4000-8000-000000000011', 'user_1'),
    ('00000000-0000-4000-8000-000000000042', '00000000-0000-4000-8000-000000000031', '00000000-0000-4000-8000-000000000012', 'user_1');

INSERT INTO subscriptions (id, customer_id, plan_id, status, paddle_subscription_id, current_period_start, current_period_end)
VALUES ('00000000-0000-4000-8000-000000000051', '00000000-0000-4000-8000-000000000031', '00000000-0000-4000-8000-000000000021', 'trialing', 'sub_a', '2026-11-01', '2026-12-01');

INSERT INTO checkout_sessions (id, client_id, customer_id, plan_id, paddle_transaction_id, success_url, cancel_url, expires_at)
VALUES ('00000000-0000-4000-8000-000000000061', '00000000-0000-4000-8000-000000000011', '00000000-0000-4000-8000-000000000031', '00000000-0000-4000-8000-000000000021', 'txn_a', 'https://a.example/success', 'https://a.example/cancel', '2026-12-01');

INSERT INTO webhook_deliveries (id, event_id, client_id, event_type, payload)
VALUES ('00000000-0000-4000-8000-000000000071', '00000000-0000-4000-8000-000000000072', '00000000-0000-4000-8000-000000000011', 'subscription.activated', '{"data":{"externalUserId":"user_1"}}');

INSERT INTO idempotency_records (id, client_id, operation, key, request_hash, expires_at)
VALUES
    ('00000000-0000-4000-8000-000000000081', '00000000-0000-4000-8000-000000000011', 'checkout', 'key_1', repeat('a', 64), '2026-12-01'),
    ('00000000-0000-4000-8000-000000000082', '00000000-0000-4000-8000-000000000012', 'checkout', 'key_1', repeat('b', 64), '2026-12-01'),
    ('00000000-0000-4000-8000-000000000083', '00000000-0000-4000-8000-000000000011', 'portal', 'key_1', repeat('c', 64), '2026-12-01');

DO $$
BEGIN
    IF (SELECT role FROM users LIMIT 1) <> 'client'
        OR (SELECT trial_period_days FROM plans LIMIT 1) <> 0
        OR NOT (SELECT is_active FROM plans LIMIT 1)
        OR (SELECT metadata FROM plans LIMIT 1) <> '{}'::jsonb
        OR (SELECT status FROM checkout_sessions LIMIT 1) <> 'pending'
        OR (SELECT status FROM idempotency_records LIMIT 1) <> 'processing'
        OR (SELECT attempt_count FROM webhook_deliveries LIMIT 1) <> 0
        OR (SELECT cancel_at_period_end FROM subscriptions LIMIT 1)
    THEN
        RAISE EXCEPTION 'application defaults changed';
    END IF;

    IF (SELECT trial_ends_at FROM subscriptions LIMIT 1) IS NOT NULL
        OR (SELECT response FROM idempotency_records LIMIT 1) IS NOT NULL
        OR (SELECT allowed_origins FROM clients LIMIT 1) IS NOT NULL
        OR (SELECT payload #>> '{data,externalUserId}' FROM webhook_deliveries LIMIT 1) <> 'user_1'
    THEN
        RAISE EXCEPTION 'nullable fields or JSON payload behavior changed';
    END IF;

    BEGIN
        INSERT INTO plans (id, client_id, name, slug, price_amount, currency, interval, paddle_price_id)
        VALUES ('00000000-0000-4000-8000-000000000023', '00000000-0000-4000-8000-000000000011', 'Duplicate', 'pro', 900, 'usd', 'month', 'pri_duplicate');
        RAISE EXCEPTION 'duplicate slug within one client was accepted';
    EXCEPTION WHEN unique_violation THEN NULL;
    END;

    BEGIN
        INSERT INTO idempotency_records (id, client_id, operation, key, request_hash, expires_at)
        VALUES ('00000000-0000-4000-8000-000000000084', '00000000-0000-4000-8000-000000000011', 'checkout', 'key_1', repeat('d', 64), '2026-12-01');
        RAISE EXCEPTION 'duplicate client/operation/idempotency key was accepted';
    EXCEPTION WHEN unique_violation THEN NULL;
    END;

    BEGIN
        UPDATE webhook_deliveries SET client_id = '00000000-0000-4000-8000-000000000099';
        RAISE EXCEPTION 'missing parent client was accepted';
    EXCEPTION WHEN foreign_key_violation THEN NULL;
    END;

    BEGIN
        INSERT INTO customers (id, email, paddle_customer_id)
        VALUES ('00000000-0000-4000-8000-000000000032', 'shared@example.test', 'ctm_other');
        RAISE EXCEPTION 'duplicate customer email was accepted';
    EXCEPTION WHEN unique_violation THEN NULL;
    END;

    BEGIN
        UPDATE subscriptions SET status = 'unknown';
        RAISE EXCEPTION 'invalid subscription status was accepted';
    EXCEPTION WHEN invalid_text_representation THEN NULL;
    END;
END $$;

-- Owner deletion cascades through its client/plan/session/subscription/delivery,
-- while a shared customer and the other client's mapping must survive.
DELETE FROM users WHERE id = '00000000-0000-4000-8000-000000000001';

DO $$
BEGIN
    IF (SELECT count(*) FROM clients) <> 1
        OR (SELECT count(*) FROM plans) <> 1
        OR (SELECT count(*) FROM customers) <> 1
        OR (SELECT count(*) FROM customer_mappings) <> 1
        OR (SELECT count(*) FROM idempotency_records) <> 1
        OR EXISTS (SELECT 1 FROM subscriptions)
        OR EXISTS (SELECT 1 FROM checkout_sessions)
        OR EXISTS (SELECT 1 FROM webhook_deliveries)
    THEN
        RAISE EXCEPTION 'cascade cleanup crossed client boundaries or left dependent records';
    END IF;
END $$;
