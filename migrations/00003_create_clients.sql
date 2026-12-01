-- clients: ported from centralized-payment-service Prisma schema.
-- UUIDs are application-generated; dates preserve TIMESTAMP(3) without time zone.

-- +goose Up
CREATE TABLE "clients" (
    "id" UUID NOT NULL,
    "name" VARCHAR(100) NOT NULL,
    "client_id" VARCHAR(50) NOT NULL,
    "secret_key_hash" VARCHAR(255) NOT NULL,
    "webhook_url" VARCHAR(255) NOT NULL,
    "webhook_secret" VARCHAR(255) NOT NULL,
    -- The original SQL migration permits NULL for this PostgreSQL array.
    "allowed_origins" TEXT[],
    "is_active" BOOLEAN NOT NULL DEFAULT true,
    "created_at" TIMESTAMP(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "user_id" UUID,
    CONSTRAINT "clients_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "clients_user_id_fkey" FOREIGN KEY ("user_id")
        REFERENCES "users"("id") ON DELETE CASCADE ON UPDATE CASCADE
);

CREATE UNIQUE INDEX "clients_client_id_key" ON "clients"("client_id");

-- +goose Down
DROP TABLE "clients";
