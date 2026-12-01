-- plans: ported from centralized-payment-service Prisma schema.
-- UUIDs are application-generated; dates preserve TIMESTAMP(3) without time zone.

-- +goose Up
CREATE TABLE "plans" (
    "id" UUID NOT NULL,
    "client_id" UUID NOT NULL,
    "name" VARCHAR(100) NOT NULL,
    "slug" VARCHAR(100) NOT NULL,
    "price_amount" INTEGER NOT NULL,
    "currency" VARCHAR(3) NOT NULL,
    "interval" VARCHAR(20) NOT NULL,
    "paddle_price_id" VARCHAR(100) NOT NULL,
    "trial_period_days" INTEGER NOT NULL DEFAULT 0,
    "metadata" JSONB DEFAULT '{}'::jsonb,
    "is_active" BOOLEAN NOT NULL DEFAULT true,
    CONSTRAINT "plans_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "plans_client_id_fkey" FOREIGN KEY ("client_id")
        REFERENCES "clients"("id") ON DELETE CASCADE ON UPDATE CASCADE
);

CREATE UNIQUE INDEX "plans_paddle_price_id_key" ON "plans"("paddle_price_id");
CREATE UNIQUE INDEX "plans_client_id_slug_key" ON "plans"("client_id", "slug");

-- +goose Down
DROP TABLE "plans";
