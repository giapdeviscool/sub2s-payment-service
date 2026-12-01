-- Extend the existing outbox without changing payloads or event IDs.
-- Claim/update in short transactions; never hold a row lock during HTTP delivery.
-- +goose Up
ALTER TABLE "webhook_deliveries"
    ADD COLUMN "lease_token" UUID,
    ADD COLUMN "lease_expires_at" TIMESTAMPTZ(6),
    ADD COLUMN "last_attempt_at" TIMESTAMPTZ(6),
    ADD COLUMN "last_error" TEXT,
    ADD COLUMN "updated_at" TIMESTAMPTZ(6) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    ADD COLUMN "provider_event_id" UUID,
    ADD COLUMN "subject_id" UUID,
    ADD CONSTRAINT "webhook_deliveries_lease_pair_check"
        CHECK (("lease_token" IS NULL) = ("lease_expires_at" IS NULL)),
    ADD CONSTRAINT "webhook_deliveries_delivered_lease_check"
        CHECK ("delivered_at" IS NULL OR "lease_token" IS NULL),
    ADD CONSTRAINT "webhook_deliveries_source_subject_check"
        CHECK ("provider_event_id" IS NULL OR "subject_id" IS NOT NULL),
    ADD CONSTRAINT "webhook_deliveries_provider_event_id_fkey"
        FOREIGN KEY ("provider_event_id") REFERENCES "provider_events"("id")
        ON DELETE SET NULL ON UPDATE CASCADE;

CREATE INDEX "webhook_deliveries_ready_idx"
    ON "webhook_deliveries"("next_retry_at", "id")
    WHERE "delivered_at" IS NULL AND "next_retry_at" IS NOT NULL;
CREATE INDEX "webhook_deliveries_expired_lease_idx"
    ON "webhook_deliveries"("lease_expires_at", "id")
    WHERE "delivered_at" IS NULL AND "lease_expires_at" IS NOT NULL;
-- One provider transaction can settle multiple charges: subject_id distinguishes
-- their callbacks while deduplicating reprocessing of the same subject/event.
CREATE UNIQUE INDEX "webhook_deliveries_source_subject_key"
    ON "webhook_deliveries"("provider_event_id", "client_id", "event_type", "subject_id")
    WHERE "provider_event_id" IS NOT NULL;
CREATE INDEX "webhook_deliveries_client_created_idx"
    ON "webhook_deliveries"("client_id", "created_at" DESC, "id");

-- +goose Down
DROP INDEX "webhook_deliveries_client_created_idx";
DROP INDEX "webhook_deliveries_source_subject_key";
DROP INDEX "webhook_deliveries_expired_lease_idx";
DROP INDEX "webhook_deliveries_ready_idx";
ALTER TABLE "webhook_deliveries"
    DROP CONSTRAINT "webhook_deliveries_provider_event_id_fkey",
    DROP CONSTRAINT "webhook_deliveries_source_subject_check",
    DROP CONSTRAINT "webhook_deliveries_delivered_lease_check",
    DROP CONSTRAINT "webhook_deliveries_lease_pair_check",
    DROP COLUMN "subject_id",
    DROP COLUMN "provider_event_id",
    DROP COLUMN "updated_at",
    DROP COLUMN "last_error",
    DROP COLUMN "last_attempt_at",
    DROP COLUMN "lease_expires_at",
    DROP COLUMN "lease_token";
