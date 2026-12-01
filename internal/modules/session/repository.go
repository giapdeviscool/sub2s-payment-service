package session

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"sub2s-payment-service/internal/database/sqlc"
	"sub2s-payment-service/internal/util/apperror"
)

type PostgresRepository struct{ queries *sqlc.Queries }

func NewPostgresRepository(db sqlc.DBTX) *PostgresRepository {
	return &PostgresRepository{queries: sqlc.New(db)}
}

func (r *PostgresRepository) FindByUsername(ctx context.Context, username string) (User, error) {
	row, err := r.queries.GetUserByUsername(ctx, username)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, apperror.New(apperror.NotFound, "User not found")
	}
	if err != nil {
		return User{}, err
	}
	return User{ID: row.ID.String(), Username: row.Username, PasswordHash: row.Password, Role: UserRole(row.Role), CreatedAt: row.CreatedAt.Time.UTC()}, nil
}

func (r *PostgresRepository) CreateAdmin(ctx context.Context, user User) (bool, error) {
	var id pgtype.UUID
	if err := id.Scan(user.ID); err != nil {
		return false, err
	}
	count, err := r.queries.CreateSeedAdmin(ctx, sqlc.CreateSeedAdminParams{ID: id, Username: user.Username, Password: user.PasswordHash})
	return count == 1, err
}

func (r *PostgresRepository) ResetAdminPassword(ctx context.Context, username, hash string) (bool, error) {
	count, err := r.queries.ResetSeedAdmin(ctx, sqlc.ResetSeedAdminParams{Username: username, Password: hash})
	return count == 1, err
}
