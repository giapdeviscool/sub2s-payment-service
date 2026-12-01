-- customers: ported from centralized-payment-service Prisma schema.
-- UUIDs are application-generated; dates preserve TIMESTAMP(3) without time zone.

-- +goose Up
CREATE TABLE "customers" (
    "id" UUID NOT NULL,
    "email" VARCHAR(255) NOT NULL,
    "paddle_customer_id" VARCHAR(100) NOT NULL,
    "created_at" TIMESTAMP(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT "customers_pkey" PRIMARY KEY ("id")
);

CREATE UNIQUE INDEX "customers_email_key" ON "customers"("email");
CREATE UNIQUE INDEX "customers_paddle_customer_id_key" ON "customers"("paddle_customer_id");

-- +goose Down
DROP TABLE "customers";
