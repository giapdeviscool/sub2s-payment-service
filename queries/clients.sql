-- name: CreateClient :one
INSERT INTO clients (id, name, client_id, secret_key_hash, webhook_url, webhook_secret, allowed_origins, user_id)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: GetClientByID :one
SELECT * FROM clients WHERE id = $1;

-- name: GetClientByCredential :one
SELECT * FROM clients WHERE client_id = $1;

-- name: ListClients :many
SELECT sqlc.embed(clients), users.username AS owner_username
FROM clients LEFT JOIN users ON users.id = clients.user_id
WHERE sqlc.arg(is_admin)::boolean OR clients.user_id = sqlc.arg(actor_id)::uuid
ORDER BY clients.created_at DESC, clients.id DESC;

-- name: UpdateClient :one
UPDATE clients SET
  name = COALESCE(sqlc.narg(name)::text, name),
  webhook_url = COALESCE(sqlc.narg(webhook_url)::text, webhook_url),
  allowed_origins = CASE WHEN sqlc.arg(set_origins)::boolean THEN sqlc.arg(allowed_origins)::text[] ELSE allowed_origins END,
  is_active = COALESCE(sqlc.narg(is_active)::boolean, is_active),
  user_id = COALESCE(sqlc.narg(user_id)::uuid, user_id)
WHERE id = sqlc.arg(id)::uuid
  AND (sqlc.arg(is_admin)::boolean OR user_id = sqlc.arg(actor_id)::uuid)
RETURNING *;

-- name: RotateClientSecret :one
UPDATE clients SET secret_key_hash = sqlc.arg(secret_key_hash)
WHERE id = sqlc.arg(id)::uuid
  AND (sqlc.arg(is_admin)::boolean OR user_id = sqlc.arg(actor_id)::uuid)
RETURNING *;
