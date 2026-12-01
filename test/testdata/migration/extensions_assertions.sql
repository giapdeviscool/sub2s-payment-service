-- Keep upgrade seed data intact so additive Down can be checked independently.
SAVEPOINT extension_assertions;

DO $$
BEGIN
    IF NOT (SELECT recovery_required FROM idempotency_records WHERE key = 'key_1')
        OR (SELECT recovery_required FROM idempotency_records WHERE key = 'cached_portal')
        OR (SELECT lease_token FROM webhook_deliveries LIMIT 1) IS NOT NULL
        OR (SELECT payload FROM webhook_deliveries LIMIT 1) <> '{"legacy":true}'::jsonb
        OR (SELECT last_provider_event_occurred_at FROM subscriptions LIMIT 1) IS NOT NULL
    THEN
        RAISE EXCEPTION 'upgrade did not preserve legacy data/recovery state';
    END IF;
END $$;

INSERT INTO provider_events (id, environment, event_id, event_type, entity_id, client_id, occurred_at, raw_body, payload)
VALUES
    ('10000000-0000-4000-8000-000000000101', 'sandbox', 'evt_same', 'transaction.completed', 'txn_batch', '00000000-0000-4000-8000-000000000012', '2026-11-24T01:02:03.123456Z', '{"event_id":"evt_same"}', '{"event_id":"evt_same"}'),
    ('10000000-0000-4000-8000-000000000102', 'production', 'evt_same', 'transaction.completed', 'txn_batch', '00000000-0000-4000-8000-000000000012', '2026-11-24T01:02:03.123456Z', '{"event_id":"evt_same"}', '{"event_id":"evt_same"}');

DO $$
DECLARE changed INTEGER;
BEGIN
    BEGIN
        INSERT INTO provider_events (id, environment, event_id, event_type, occurred_at, raw_body, payload)
        VALUES ('10000000-0000-4000-8000-000000000103', 'sandbox', 'evt_same', 'transaction.completed', CURRENT_TIMESTAMP, '{}', '{}');
        RAISE EXCEPTION 'duplicate provider event within one environment was accepted';
    EXCEPTION WHEN unique_violation THEN NULL;
    END;
    BEGIN
        UPDATE provider_events SET status = 'processing' WHERE id = '10000000-0000-4000-8000-000000000101';
        RAISE EXCEPTION 'processing inbox event without a lease was accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;

    UPDATE provider_events SET status = 'processing', attempt_count = 1,
        lease_token = '10000000-0000-4000-8000-000000000111', lease_expires_at = CURRENT_TIMESTAMP - INTERVAL '1 second'
    WHERE id = '10000000-0000-4000-8000-000000000101';
    UPDATE provider_events SET attempt_count = attempt_count + 1,
        lease_token = '10000000-0000-4000-8000-000000000112', lease_expires_at = CURRENT_TIMESTAMP + INTERVAL '1 minute'
    WHERE id = '10000000-0000-4000-8000-000000000101' AND lease_expires_at <= CURRENT_TIMESTAMP;
    GET DIAGNOSTICS changed = ROW_COUNT;
    IF changed <> 1 THEN RAISE EXCEPTION 'expired inbox lease could not be recovered'; END IF;

    UPDATE provider_events SET status = 'processed', processed_at = CURRENT_TIMESTAMP,
        next_retry_at = NULL, lease_token = NULL, lease_expires_at = NULL
    WHERE id = '10000000-0000-4000-8000-000000000101'
        AND lease_token = '10000000-0000-4000-8000-000000000111' AND lease_expires_at > CURRENT_TIMESTAMP;
    GET DIAGNOSTICS changed = ROW_COUNT;
    IF changed <> 0 THEN RAISE EXCEPTION 'stale inbox worker completed another lease'; END IF;

    UPDATE provider_events SET status = 'processed', processed_at = CURRENT_TIMESTAMP,
        next_retry_at = NULL, lease_token = NULL, lease_expires_at = NULL
    WHERE id = '10000000-0000-4000-8000-000000000101'
        AND lease_token = '10000000-0000-4000-8000-000000000112' AND lease_expires_at > CURRENT_TIMESTAMP;
    GET DIAGNOSTICS changed = ROW_COUNT;
    IF changed <> 1 THEN RAISE EXCEPTION 'current inbox worker could not complete its lease'; END IF;
END $$;

-- Two charges in one Paddle transaction each need a callback of the same type.
INSERT INTO webhook_deliveries (id, event_id, client_id, event_type, payload, provider_event_id, subject_id, next_retry_at)
VALUES
    ('10000000-0000-4000-8000-000000000201', '10000000-0000-4000-8000-000000000211', '00000000-0000-4000-8000-000000000012', 'charge.paid', '{}', '10000000-0000-4000-8000-000000000101', '10000000-0000-4000-8000-000000000301', CURRENT_TIMESTAMP),
    ('10000000-0000-4000-8000-000000000202', '10000000-0000-4000-8000-000000000212', '00000000-0000-4000-8000-000000000012', 'charge.paid', '{}', '10000000-0000-4000-8000-000000000101', '10000000-0000-4000-8000-000000000302', CURRENT_TIMESTAMP);

DO $$
DECLARE changed INTEGER;
BEGIN
    BEGIN
        INSERT INTO webhook_deliveries (id, event_id, client_id, event_type, payload, provider_event_id, subject_id)
        VALUES ('10000000-0000-4000-8000-000000000203', '10000000-0000-4000-8000-000000000213', '00000000-0000-4000-8000-000000000012', 'charge.paid', '{}', '10000000-0000-4000-8000-000000000101', '10000000-0000-4000-8000-000000000301');
        RAISE EXCEPTION 'reprocessing duplicated a subject callback';
    EXCEPTION WHEN unique_violation THEN NULL;
    END;
    BEGIN
        UPDATE webhook_deliveries SET lease_token = '10000000-0000-4000-8000-000000000221'
        WHERE id = '10000000-0000-4000-8000-000000000201';
        RAISE EXCEPTION 'partial delivery lease was accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;

    UPDATE webhook_deliveries SET lease_token = '10000000-0000-4000-8000-000000000221',
        lease_expires_at = CURRENT_TIMESTAMP - INTERVAL '1 second'
    WHERE id = '10000000-0000-4000-8000-000000000201';
    UPDATE webhook_deliveries SET lease_token = '10000000-0000-4000-8000-000000000222',
        lease_expires_at = CURRENT_TIMESTAMP + INTERVAL '1 minute'
    WHERE id = '10000000-0000-4000-8000-000000000201' AND lease_expires_at <= CURRENT_TIMESTAMP;
    UPDATE webhook_deliveries SET delivered_at = CURRENT_TIMESTAMP, lease_token = NULL, lease_expires_at = NULL
    WHERE id = '10000000-0000-4000-8000-000000000201'
        AND lease_token = '10000000-0000-4000-8000-000000000221' AND lease_expires_at > CURRENT_TIMESTAMP;
    GET DIAGNOSTICS changed = ROW_COUNT;
    IF changed <> 0 THEN RAISE EXCEPTION 'stale delivery worker completed another lease'; END IF;
    UPDATE webhook_deliveries SET delivered_at = CURRENT_TIMESTAMP, next_retry_at = NULL,
        lease_token = NULL, lease_expires_at = NULL, attempt_count = attempt_count + 1
    WHERE id = '10000000-0000-4000-8000-000000000201'
        AND lease_token = '10000000-0000-4000-8000-000000000222' AND lease_expires_at > CURRENT_TIMESTAMP;
    GET DIAGNOSTICS changed = ROW_COUNT;
    IF changed <> 1 THEN RAISE EXCEPTION 'current delivery worker could not complete its lease'; END IF;
END $$;

-- Generic idempotency expiry never authorizes repeating an uncertain side effect.
UPDATE idempotency_records SET lease_token = '10000000-0000-4000-8000-000000000401',
    lease_expires_at = CURRENT_TIMESTAMP - INTERVAL '1 second'
WHERE key = 'key_1';
DO $$
BEGIN
    IF NOT (SELECT recovery_required FROM idempotency_records WHERE key = 'key_1') THEN
        RAISE EXCEPTION 'expired lease lost the need for provider reconciliation';
    END IF;
    BEGIN
        UPDATE idempotency_records SET status = 'completed', http_status = 200, response = '{}'
        WHERE key = 'key_1';
        RAISE EXCEPTION 'completed idempotency record retained recovery/lease state';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
END $$;
UPDATE idempotency_records SET status = 'completed', http_status = 200, response = '{}',
    recovery_required = false, lease_token = NULL, lease_expires_at = NULL WHERE key = 'key_1';

DO $$
DECLARE changed INTEGER;
BEGIN
    UPDATE subscriptions SET last_provider_event_id = 'evt_new', last_provider_event_environment = 'sandbox',
        last_provider_event_occurred_at = '2026-11-24T01:02:03.000001Z';
    UPDATE subscriptions SET last_provider_event_id = 'evt_old', last_provider_event_occurred_at = '2026-11-24T01:02:03.000000Z'
    WHERE last_provider_event_occurred_at < '2026-11-24T01:02:03.000000Z';
    GET DIAGNOSTICS changed = ROW_COUNT;
    IF changed <> 0 THEN RAISE EXCEPTION 'conditional update allowed an older provider event'; END IF;
    UPDATE subscriptions SET last_provider_event_id = 'evt_newer', last_provider_event_occurred_at = '2026-11-24T01:02:03.000002Z'
    WHERE last_provider_event_occurred_at < '2026-11-24T01:02:03.000002Z';
    GET DIAGNOSTICS changed = ROW_COUNT;
    IF changed <> 1 OR (SELECT to_char(last_provider_event_occurred_at, 'US') FROM subscriptions LIMIT 1) <> '000002' THEN
        RAISE EXCEPTION 'event watermark lost microsecond order';
    END IF;
    BEGIN
        UPDATE subscriptions SET last_provider_event_environment = NULL;
        RAISE EXCEPTION 'partial subscription event watermark was accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
END $$;

INSERT INTO clients (id, name, client_id, secret_key_hash, webhook_url, webhook_secret)
VALUES ('00000000-0000-4000-8000-000000000013', 'App C', 'client_c', 'hash', 'https://c.example/webhook', 'whsec_c');
INSERT INTO plans (id, client_id, name, slug, price_amount, currency, interval, paddle_price_id)
VALUES ('00000000-0000-4000-8000-000000000023', '00000000-0000-4000-8000-000000000013', 'Pro C', 'pro', 900, 'usd', 'month', 'pri_c');
INSERT INTO subscriptions (id, customer_id, plan_id, status, paddle_subscription_id, current_period_start, current_period_end)
VALUES ('00000000-0000-4000-8000-000000000053', '00000000-0000-4000-8000-000000000031', '00000000-0000-4000-8000-000000000023', 'active', 'sub_c', '2026-11-01', '2026-12-01');
INSERT INTO customers (id, email, paddle_customer_id)
VALUES ('00000000-0000-4000-8000-000000000032', 'another@example.test', 'ctm_another');

INSERT INTO charges (id, client_id, subscription_id, plan_id, customer_id, external_user_id, environment, amount, description, effective_from, status, idempotency_key, request_hash)
VALUES
    ('10000000-0000-4000-8000-000000000301', '00000000-0000-4000-8000-000000000012', '00000000-0000-4000-8000-000000000052', '00000000-0000-4000-8000-000000000022', '00000000-0000-4000-8000-000000000031', 'user_1', 'sandbox', 3500, 'Usage charge', 'next_billing_period', 'scheduled', 'charge_key', repeat('a', 64)),
    ('10000000-0000-4000-8000-000000000302', '00000000-0000-4000-8000-000000000012', '00000000-0000-4000-8000-000000000052', '00000000-0000-4000-8000-000000000022', '00000000-0000-4000-8000-000000000031', 'user_1', 'sandbox', 1500, 'Other charge', 'immediately', 'pending', NULL, repeat('b', 64)),
    ('10000000-0000-4000-8000-000000000303', '00000000-0000-4000-8000-000000000013', '00000000-0000-4000-8000-000000000053', '00000000-0000-4000-8000-000000000023', '00000000-0000-4000-8000-000000000031', 'user_1', 'sandbox', 900, 'Client C charge', 'immediately', 'processing', 'charge_key', repeat('c', 64));

DO $$
BEGIN
    IF (SELECT paddle_transaction_id FROM charges WHERE id = '10000000-0000-4000-8000-000000000301') IS NOT NULL THEN
        RAISE EXCEPTION 'scheduled charge invented a transaction ID';
    END IF;
    BEGIN
        INSERT INTO charges (id, client_id, subscription_id, plan_id, customer_id, external_user_id, environment, amount, description, idempotency_key, request_hash)
        SELECT '10000000-0000-4000-8000-000000000304', client_id, subscription_id, plan_id, customer_id, external_user_id, environment, amount, description, idempotency_key, request_hash
        FROM charges WHERE id = '10000000-0000-4000-8000-000000000301';
        RAISE EXCEPTION 'duplicate durable charge key was accepted';
    EXCEPTION WHEN unique_violation THEN NULL;
    END;
    BEGIN
        UPDATE charges SET client_id = '00000000-0000-4000-8000-000000000013'
        WHERE id = '10000000-0000-4000-8000-000000000302';
        RAISE EXCEPTION 'charge accepted a subscription from another client';
    EXCEPTION WHEN foreign_key_violation THEN NULL;
    END;
    BEGIN
        UPDATE charges SET customer_id = '00000000-0000-4000-8000-000000000032'
        WHERE id = '10000000-0000-4000-8000-000000000302';
        RAISE EXCEPTION 'charge accepted a different customer than its subscription';
    EXCEPTION WHEN foreign_key_violation THEN NULL;
    END;
    BEGIN
        UPDATE charges SET status = 'paid' WHERE id = '10000000-0000-4000-8000-000000000302';
        RAISE EXCEPTION 'paid charge without transaction/payment evidence was accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
    BEGIN
        UPDATE charges SET amount = 0 WHERE id = '10000000-0000-4000-8000-000000000302';
        RAISE EXCEPTION 'zero charge amount was accepted';
    EXCEPTION WHEN check_violation THEN NULL;
    END;
END $$;

UPDATE charges SET status = 'paid', paddle_transaction_id = 'txn_batch', paddle_transaction_item_id = 'line_1', paid_at = CURRENT_TIMESTAMP
WHERE id = '10000000-0000-4000-8000-000000000301';
UPDATE charges SET status = 'payment_failed', paddle_transaction_id = 'txn_batch', paddle_transaction_item_id = 'line_2', failed_at = CURRENT_TIMESTAMP, failure_code = 'declined'
WHERE id = '10000000-0000-4000-8000-000000000302';
UPDATE charges SET status = 'creation_failed', failed_at = CURRENT_TIMESTAMP, failure_message = 'Paddle rejected creation'
WHERE id = '10000000-0000-4000-8000-000000000303';
DO $$
BEGIN
    BEGIN
        UPDATE charges SET paddle_transaction_item_id = 'line_1' WHERE id = '10000000-0000-4000-8000-000000000302';
        RAISE EXCEPTION 'same transaction line was assigned to two charges';
    EXCEPTION WHEN unique_violation THEN NULL;
    END;
END $$;

DELETE FROM provider_events WHERE id = '10000000-0000-4000-8000-000000000101';
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM webhook_deliveries WHERE provider_event_id = '10000000-0000-4000-8000-000000000101')
        OR (SELECT count(*) FROM webhook_deliveries WHERE subject_id IS NOT NULL) <> 2
    THEN RAISE EXCEPTION 'inbox deletion removed outgoing delivery identity'; END IF;
END $$;
DELETE FROM clients WHERE id = '00000000-0000-4000-8000-000000000012';
DO $$
BEGIN
    IF (SELECT count(*) FROM charges) <> 1
        OR (SELECT client_id FROM provider_events WHERE id = '10000000-0000-4000-8000-000000000102') IS NOT NULL
    THEN RAISE EXCEPTION 'new foreign keys broke client cascade/retained inbox'; END IF;
END $$;

ROLLBACK TO SAVEPOINT extension_assertions;
RELEASE SAVEPOINT extension_assertions;
