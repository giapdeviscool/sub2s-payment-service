-- A lease is a fencing mechanism, not permission to repeat a Paddle side effect.
-- Set recovery_required before sending an external write, clear after resolution.
-- +goose Up
ALTER TABLE "idempotency_records"
    ADD COLUMN "lease_token" UUID,
    ADD COLUMN "lease_expires_at" TIMESTAMPTZ(6),
    ADD COLUMN "attempt_count" INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN "recovery_required" BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN "provider_resource_id" VARCHAR(100),
    ADD COLUMN "last_error" TEXT,
    ADD COLUMN "updated_at" TIMESTAMPTZ(6) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    ADD CONSTRAINT "idempotency_records_lease_pair_check"
        CHECK (("lease_token" IS NULL) = ("lease_expires_at" IS NULL)),
    ADD CONSTRAINT "idempotency_records_completed_lease_check"
        CHECK ("status" <> 'completed' OR "lease_token" IS NULL),
    ADD CONSTRAINT "idempotency_records_recovery_check"
        CHECK (NOT "recovery_required" OR "status" = 'processing'),
    ADD CONSTRAINT "idempotency_records_attempt_count_check" CHECK ("attempt_count" >= 0);

-- The old service did not record whether a processing request reached Paddle.
-- Preserve records and hashes, but require reconciliation instead of replaying
-- their provider calls after adopting the new recovery protocol.
UPDATE "idempotency_records" SET "recovery_required" = true WHERE "status" = 'processing';

CREATE INDEX "idempotency_records_recovery_idx"
    ON "idempotency_records"("recovery_required", "lease_expires_at", "id")
    WHERE "status" = 'processing';
CREATE INDEX "idempotency_records_completed_expiry_idx"
    ON "idempotency_records"("expires_at", "id") WHERE "status" = 'completed';

-- +goose Down
DROP INDEX "idempotency_records_completed_expiry_idx";
DROP INDEX "idempotency_records_recovery_idx";
ALTER TABLE "idempotency_records"
    DROP CONSTRAINT "idempotency_records_attempt_count_check",
    DROP CONSTRAINT "idempotency_records_recovery_check",
    DROP CONSTRAINT "idempotency_records_completed_lease_check",
    DROP CONSTRAINT "idempotency_records_lease_pair_check",
    DROP COLUMN "updated_at",
    DROP COLUMN "last_error",
    DROP COLUMN "provider_resource_id",
    DROP COLUMN "recovery_required",
    DROP COLUMN "attempt_count",
    DROP COLUMN "lease_expires_at",
    DROP COLUMN "lease_token";
