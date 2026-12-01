-- customer_mappings: ported from centralized-payment-service Prisma schema.
-- UUIDs are application-generated; dates preserve TIMESTAMP(3) without time zone.

-- +goose Up
CREATE TABLE "customer_mappings" (
    "id" UUID NOT NULL,
    "customer_id" UUID NOT NULL,
    "client_id" UUID NOT NULL,
    "external_user_id" VARCHAR(100) NOT NULL,
    "created_at" TIMESTAMP(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT "customer_mappings_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "customer_mappings_customer_id_fkey" FOREIGN KEY ("customer_id")
        REFERENCES "customers"("id") ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT "customer_mappings_client_id_fkey" FOREIGN KEY ("client_id")
        REFERENCES "clients"("id") ON DELETE CASCADE ON UPDATE CASCADE
);

CREATE UNIQUE INDEX "customer_mappings_client_id_external_user_id_key"
    ON "customer_mappings"("client_id", "external_user_id");

-- +goose Down
DROP TABLE "customer_mappings";
