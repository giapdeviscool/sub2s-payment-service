-- Durable Paddle webhook inbox. Ingress verifies the original body before insert.
-- Workers claim with a lease and commit state/outbox writes with inbox completion.
-- +goose Up
CREATE TABLE "provider_events" (
    "id" UUID NOT NULL,
    "environment" VARCHAR(16) NOT NULL,
    "event_id" VARCHAR(100) NOT NULL,
    "event_type" VARCHAR(100) NOT NULL,
    "entity_id" VARCHAR(100),
    "client_id" UUID,
    "occurred_at" TIMESTAMPTZ(6) NOT NULL,
    "received_at" TIMESTAMPTZ(6) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "raw_body" TEXT NOT NULL,
    "payload" JSONB NOT NULL,
    "status" VARCHAR(16) NOT NULL DEFAULT 'pending',
    "attempt_count" INTEGER NOT NULL DEFAULT 0,
    "next_retry_at" TIMESTAMPTZ(6) DEFAULT CURRENT_TIMESTAMP,
    "lease_token" UUID,
    "lease_expires_at" TIMESTAMPTZ(6),
    "processed_at" TIMESTAMPTZ(6),
    "last_error" TEXT,
    "updated_at" TIMESTAMPTZ(6) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT "provider_events_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "provider_events_environment_check"
        CHECK ("environment" IN ('sandbox', 'production')),
    CONSTRAINT "provider_events_status_check"
        CHECK ("status" IN ('pending', 'processing', 'processed', 'failed', 'ignored')),
    CONSTRAINT "provider_events_event_identity_check"
        CHECK (length("event_id") > 0 AND length("event_type") > 0),
    CONSTRAINT "provider_events_payload_check" CHECK (jsonb_typeof("payload") = 'object'),
    CONSTRAINT "provider_events_attempt_count_check" CHECK ("attempt_count" >= 0),
    CONSTRAINT "provider_events_lease_pair_check"
        CHECK (("lease_token" IS NULL) = ("lease_expires_at" IS NULL)),
    CONSTRAINT "provider_events_processing_lease_check"
        CHECK (("status" = 'processing') = ("lease_token" IS NOT NULL)),
    CONSTRAINT "provider_events_terminal_check"
        CHECK (
            (("status" IN ('processed', 'ignored')) = ("processed_at" IS NOT NULL))
            AND ("status" NOT IN ('processed', 'ignored') OR "next_retry_at" IS NULL)
        ),
    CONSTRAINT "provider_events_client_id_fkey" FOREIGN KEY ("client_id")
        REFERENCES "clients"("id") ON DELETE SET NULL ON UPDATE CASCADE
);

CREATE UNIQUE INDEX "provider_events_environment_event_id_key"
    ON "provider_events"("environment", "event_id");
CREATE INDEX "provider_events_ready_idx" ON "provider_events"("next_retry_at", "id")
    WHERE "status" IN ('pending', 'failed') AND "next_retry_at" IS NOT NULL;
CREATE INDEX "provider_events_expired_lease_idx" ON "provider_events"("lease_expires_at", "id")
    WHERE "status" = 'processing';
CREATE INDEX "provider_events_entity_idx"
    ON "provider_events"("environment", "entity_id", "occurred_at", "id")
    WHERE "entity_id" IS NOT NULL;
CREATE INDEX "provider_events_client_id_idx" ON "provider_events"("client_id")
    WHERE "client_id" IS NOT NULL;

-- +goose Down
DROP TABLE "provider_events";
