-- subscriptions: ported from centralized-payment-service Prisma schema.
-- UUIDs are application-generated; dates preserve TIMESTAMP(3) without time zone.

-- +goose Up
CREATE TABLE "subscriptions" (
    "id" UUID NOT NULL,
    "customer_id" UUID NOT NULL,
    "plan_id" UUID NOT NULL,
    "status" "SubscriptionStatus" NOT NULL,
    "paddle_subscription_id" VARCHAR(100) NOT NULL,
    "current_period_start" TIMESTAMP(3) NOT NULL,
    "current_period_end" TIMESTAMP(3) NOT NULL,
    "cancel_at_period_end" BOOLEAN NOT NULL DEFAULT false,
    "trial_ends_at" TIMESTAMP(3),
    CONSTRAINT "subscriptions_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "subscriptions_customer_id_fkey" FOREIGN KEY ("customer_id")
        REFERENCES "customers"("id") ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT "subscriptions_plan_id_fkey" FOREIGN KEY ("plan_id")
        REFERENCES "plans"("id") ON DELETE CASCADE ON UPDATE CASCADE
);

CREATE UNIQUE INDEX "subscriptions_paddle_subscription_id_key"
    ON "subscriptions"("paddle_subscription_id");

-- +goose Down
DROP TABLE "subscriptions";
