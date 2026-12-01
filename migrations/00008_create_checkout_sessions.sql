-- checkout_sessions: ported from centralized-payment-service Prisma schema.
-- UUIDs are application-generated; dates preserve TIMESTAMP(3) without time zone.

-- +goose Up
CREATE TABLE "checkout_sessions" (
    "id" UUID NOT NULL,
    "client_id" UUID NOT NULL,
    "customer_id" UUID NOT NULL,
    "plan_id" UUID NOT NULL,
    "paddle_transaction_id" VARCHAR(100) NOT NULL,
    "status" "CheckoutSessionStatus" NOT NULL DEFAULT 'pending',
    "success_url" VARCHAR(255) NOT NULL,
    "cancel_url" VARCHAR(255) NOT NULL,
    "expires_at" TIMESTAMP(3) NOT NULL,
    "created_at" TIMESTAMP(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT "checkout_sessions_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "checkout_sessions_client_id_fkey" FOREIGN KEY ("client_id")
        REFERENCES "clients"("id") ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT "checkout_sessions_customer_id_fkey" FOREIGN KEY ("customer_id")
        REFERENCES "customers"("id") ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT "checkout_sessions_plan_id_fkey" FOREIGN KEY ("plan_id")
        REFERENCES "plans"("id") ON DELETE CASCADE ON UPDATE CASCADE
);

CREATE UNIQUE INDEX "checkout_sessions_paddle_transaction_id_key"
    ON "checkout_sessions"("paddle_transaction_id");

-- +goose Down
DROP TABLE "checkout_sessions";
