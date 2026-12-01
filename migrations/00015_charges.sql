-- Durable local charge identity and real Paddle correlation. An accepted or
-- scheduled charge is not paid. Status values match payment-gateway-sdk.
-- +goose Up
-- Composite keys let charge foreign keys enforce the subscription's customer,
-- plan and client ownership together, instead of independent valid-but-wrong IDs.
ALTER TABLE "plans" ADD CONSTRAINT "plans_id_client_id_key" UNIQUE ("id", "client_id");
ALTER TABLE "subscriptions" ADD CONSTRAINT "subscriptions_id_plan_customer_key"
    UNIQUE ("id", "plan_id", "customer_id");

CREATE TABLE "charges" (
    "id" UUID NOT NULL,
    "client_id" UUID NOT NULL,
    "subscription_id" UUID NOT NULL,
    "plan_id" UUID NOT NULL,
    "customer_id" UUID NOT NULL,
    "external_user_id" VARCHAR(100) NOT NULL,
    "environment" VARCHAR(16) NOT NULL,
    "amount" BIGINT NOT NULL,
    "currency" VARCHAR(3) NOT NULL DEFAULT 'usd',
    "description" VARCHAR(200) NOT NULL,
    "effective_from" VARCHAR(24) NOT NULL DEFAULT 'immediately',
    "status" VARCHAR(20) NOT NULL DEFAULT 'processing',
    "idempotency_key" VARCHAR(100),
    "request_hash" VARCHAR(64) NOT NULL,
    "paddle_transaction_id" VARCHAR(100),
    "paddle_transaction_item_id" VARCHAR(100),
    "paddle_price_id" VARCHAR(100),
    "last_provider_event_id" VARCHAR(100),
    "last_provider_event_occurred_at" TIMESTAMPTZ(6),
    "recovery_required" BOOLEAN NOT NULL DEFAULT false,
    "last_error" TEXT,
    "failure_code" VARCHAR(100),
    "failure_message" TEXT,
    "paid_at" TIMESTAMPTZ(6),
    "failed_at" TIMESTAMPTZ(6),
    "created_at" TIMESTAMPTZ(6) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "updated_at" TIMESTAMPTZ(6) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT "charges_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "charges_environment_check" CHECK ("environment" IN ('sandbox', 'production')),
    CONSTRAINT "charges_amount_check" CHECK ("amount" > 0),
    CONSTRAINT "charges_currency_check" CHECK ("currency" ~ '^[a-z]{3}$'),
    CONSTRAINT "charges_description_check" CHECK (length("description") >= 2),
    CONSTRAINT "charges_external_user_check" CHECK (length("external_user_id") > 0),
    CONSTRAINT "charges_effective_from_check"
        CHECK ("effective_from" IN ('immediately', 'next_billing_period')),
    CONSTRAINT "charges_status_check"
        CHECK ("status" IN ('processing', 'pending', 'scheduled', 'paid', 'payment_failed', 'creation_failed')),
    CONSTRAINT "charges_idempotency_key_check" CHECK (length("idempotency_key") > 0),
    CONSTRAINT "charges_request_hash_check" CHECK ("request_hash" ~ '^[0-9a-f]{64}$'),
    CONSTRAINT "charges_transaction_id_check" CHECK (length("paddle_transaction_id") > 0),
    CONSTRAINT "charges_transaction_item_check"
        CHECK ("paddle_transaction_item_id" IS NULL
            OR (length("paddle_transaction_item_id") > 0 AND "paddle_transaction_id" IS NOT NULL)),
    CONSTRAINT "charges_paid_check" CHECK (
        (("status" = 'paid') = ("paid_at" IS NOT NULL))
        AND ("status" <> 'paid' OR "paddle_transaction_id" IS NOT NULL)
    ),
    CONSTRAINT "charges_failed_check" CHECK (
        ("status" NOT IN ('payment_failed', 'creation_failed') OR "failed_at" IS NOT NULL)
        AND ("status" <> 'payment_failed' OR "paddle_transaction_id" IS NOT NULL)
    ),
    CONSTRAINT "charges_event_watermark_check"
        CHECK (("last_provider_event_id" IS NULL) = ("last_provider_event_occurred_at" IS NULL)),
    CONSTRAINT "charges_event_identity_check" CHECK (length("last_provider_event_id") > 0),
    CONSTRAINT "charges_client_id_fkey" FOREIGN KEY ("client_id")
        REFERENCES "clients"("id") ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT "charges_plan_client_fkey" FOREIGN KEY ("plan_id", "client_id")
        REFERENCES "plans"("id", "client_id") ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT "charges_subscription_plan_customer_fkey"
        FOREIGN KEY ("subscription_id", "plan_id", "customer_id")
        REFERENCES "subscriptions"("id", "plan_id", "customer_id")
        ON DELETE CASCADE ON UPDATE CASCADE
);

-- This durable key survives expiry of the generic idempotency response cache.
CREATE UNIQUE INDEX "charges_client_idempotency_key"
    ON "charges"("client_id", "idempotency_key") WHERE "idempotency_key" IS NOT NULL;
CREATE UNIQUE INDEX "charges_transaction_item_key"
    ON "charges"("environment", "paddle_transaction_id", "paddle_transaction_item_id")
    WHERE "paddle_transaction_item_id" IS NOT NULL;
CREATE INDEX "charges_client_user_created_idx"
    ON "charges"("client_id", "external_user_id", "created_at" DESC, "id");
CREATE INDEX "charges_subscription_id_idx" ON "charges"("subscription_id");
CREATE INDEX "charges_transaction_idx" ON "charges"("environment", "paddle_transaction_id")
    WHERE "paddle_transaction_id" IS NOT NULL;
CREATE INDEX "charges_price_idx" ON "charges"("environment", "paddle_price_id")
    WHERE "paddle_price_id" IS NOT NULL;
CREATE INDEX "charges_recovery_idx" ON "charges"("recovery_required", "updated_at", "id")
    WHERE "status" IN ('processing', 'pending', 'scheduled');

-- +goose Down
DROP TABLE "charges";
ALTER TABLE "subscriptions" DROP CONSTRAINT "subscriptions_id_plan_customer_key";
ALTER TABLE "plans" DROP CONSTRAINT "plans_id_client_id_key";
