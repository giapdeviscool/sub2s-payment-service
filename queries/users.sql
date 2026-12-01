-- name: GetUserByUsername :one
SELECT * FROM users WHERE username = $1;

-- name: UserExists :one
SELECT EXISTS(SELECT 1 FROM users WHERE id = $1);

-- name: CreateSeedAdmin :execrows
INSERT INTO users (id, username, password, role)
VALUES ($1, $2, $3, 'admin')
ON CONFLICT (username) DO NOTHING;

-- name: ResetSeedAdmin :execrows
UPDATE users SET password = $2 WHERE username = $1 AND role = 'admin';
