-- Enum types shared by the payment tables. Preserve Prisma enum names/values.

-- +goose Up
CREATE TYPE "SubscriptionStatus" AS ENUM ('active', 'past_due', 'canceled', 'trialing', 'unpaid');
CREATE TYPE "CheckoutSessionStatus" AS ENUM ('pending', 'completed', 'expired');
CREATE TYPE "IdempotencyStatus" AS ENUM ('processing', 'completed');
CREATE TYPE "UserRole" AS ENUM ('admin', 'client');

-- +goose Down
DROP TYPE "UserRole";
DROP TYPE "IdempotencyStatus";
DROP TYPE "CheckoutSessionStatus";
DROP TYPE "SubscriptionStatus";
