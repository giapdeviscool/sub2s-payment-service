-- Keep the provider timestamp at microsecond precision; received_at is not order.
-- Existing subscriptions have no known watermark and remain NULL until resolved.
-- +goose Up
ALTER TABLE "subscriptions"
    ADD COLUMN "last_provider_event_id" VARCHAR(100),
    ADD COLUMN "last_provider_event_environment" VARCHAR(16),
    ADD COLUMN "last_provider_event_occurred_at" TIMESTAMPTZ(6),
    ADD CONSTRAINT "subscriptions_event_watermark_check" CHECK (
        ("last_provider_event_id" IS NULL
            AND "last_provider_event_environment" IS NULL
            AND "last_provider_event_occurred_at" IS NULL)
        OR ("last_provider_event_id" IS NOT NULL
            AND "last_provider_event_environment" IS NOT NULL
            AND "last_provider_event_occurred_at" IS NOT NULL)
    ),
    ADD CONSTRAINT "subscriptions_event_environment_check"
        CHECK ("last_provider_event_environment" IN ('sandbox', 'production')),
    ADD CONSTRAINT "subscriptions_event_identity_check"
        CHECK (length("last_provider_event_id") > 0);

-- +goose Down
ALTER TABLE "subscriptions"
    DROP CONSTRAINT "subscriptions_event_identity_check",
    DROP CONSTRAINT "subscriptions_event_environment_check",
    DROP CONSTRAINT "subscriptions_event_watermark_check",
    DROP COLUMN "last_provider_event_occurred_at",
    DROP COLUMN "last_provider_event_environment",
    DROP COLUMN "last_provider_event_id";
