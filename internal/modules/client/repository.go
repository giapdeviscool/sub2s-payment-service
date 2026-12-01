package client

import (
	"context"
	"errors"

	"sub2s-payment-service/internal/database/sqlc"
	"sub2s-payment-service/internal/identity"
	"sub2s-payment-service/internal/util/apperror"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

type PostgresRepository struct{ queries *sqlc.Queries }

func NewPostgresRepository(db sqlc.DBTX) *PostgresRepository {
	return &PostgresRepository{queries: sqlc.New(db)}
}

func (r *PostgresRepository) Create(ctx context.Context, client Client) (Client, error) {
	id, err := uuid(client.ID)
	if err != nil {
		return Client{}, err
	}
	var owner pgtype.UUID
	if client.UserID != nil {
		owner, err = uuid(*client.UserID)
		if err != nil {
			return Client{}, err
		}
	}
	row, err := r.queries.CreateClient(ctx, sqlc.CreateClientParams{ID: id, Name: client.Name, ClientID: client.ClientID,
		SecretKeyHash: client.SecretKeyHash, WebhookUrl: client.WebhookURL, WebhookSecret: client.WebhookSecret,
		AllowedOrigins: client.AllowedOrigins, UserID: owner})
	return fromDB(row), repositoryError(err)
}

func (r *PostgresRepository) Get(ctx context.Context, id string) (Client, error) {
	parsed, err := uuid(id)
	if err != nil {
		return Client{}, err
	}
	row, err := r.queries.GetClientByID(ctx, parsed)
	return fromDB(row), repositoryError(err)
}

func (r *PostgresRepository) GetByCredential(ctx context.Context, credentialID string) (Client, error) {
	row, err := r.queries.GetClientByCredential(ctx, credentialID)
	return fromDB(row), repositoryError(err)
}

func (r *PostgresRepository) List(ctx context.Context, actor identity.User) ([]OwnedClient, error) {
	actorID, err := uuid(actor.ID)
	if err != nil {
		return nil, err
	}
	rows, err := r.queries.ListClients(ctx, sqlc.ListClientsParams{IsAdmin: actor.Role == identity.Admin, ActorID: actorID})
	if err != nil {
		return nil, err
	}
	result := make([]OwnedClient, 0, len(rows))
	for _, row := range rows {
		var username *string
		if row.OwnerUsername.Valid {
			value := row.OwnerUsername.String
			username = &value
		}
		result = append(result, OwnedClient{Client: fromDB(row.Client), OwnerUsername: username})
	}
	return result, nil
}

func (r *PostgresRepository) Update(ctx context.Context, id string, actor identity.User, request UpdateRequest) (Client, error) {
	parsed, err := uuid(id)
	if err != nil {
		return Client{}, err
	}
	actorID, err := uuid(actor.ID)
	if err != nil {
		return Client{}, err
	}
	params := sqlc.UpdateClientParams{ID: parsed, IsAdmin: actor.Role == identity.Admin, ActorID: actorID}
	if request.Name != nil {
		params.Name = pgtype.Text{String: *request.Name, Valid: true}
	}
	if request.WebhookURL != nil {
		params.WebhookUrl = pgtype.Text{String: *request.WebhookURL, Valid: true}
	}
	if request.IsActive != nil {
		params.IsActive = pgtype.Bool{Bool: *request.IsActive, Valid: true}
	}
	if request.AllowedOrigins != nil {
		params.SetOrigins = true
		params.AllowedOrigins = *request.AllowedOrigins
	}
	if request.UserID != nil {
		if actor.Role != identity.Admin {
			return Client{}, apperror.New(apperror.Forbidden, "Only admin can transfer ownership")
		}
		params.UserID, err = uuid(*request.UserID)
		if err != nil {
			return Client{}, err
		}
	}
	row, err := r.queries.UpdateClient(ctx, params)
	if errors.Is(err, pgx.ErrNoRows) {
		return Client{}, apperror.New(apperror.Forbidden, "Client application is no longer accessible")
	}
	return fromDB(row), repositoryError(err)
}

func (r *PostgresRepository) Rotate(ctx context.Context, id string, actor identity.User, hash string) (Client, error) {
	parsed, err := uuid(id)
	if err != nil {
		return Client{}, err
	}
	actorID, err := uuid(actor.ID)
	if err != nil {
		return Client{}, err
	}
	row, err := r.queries.RotateClientSecret(ctx, sqlc.RotateClientSecretParams{ID: parsed, IsAdmin: actor.Role == identity.Admin, ActorID: actorID, SecretKeyHash: hash})
	if errors.Is(err, pgx.ErrNoRows) {
		return Client{}, apperror.New(apperror.Forbidden, "Client application is no longer accessible")
	}
	return fromDB(row), repositoryError(err)
}

func (r *PostgresRepository) UserExists(ctx context.Context, id string) (bool, error) {
	parsed, err := uuid(id)
	if err != nil {
		return false, err
	}
	return r.queries.UserExists(ctx, parsed)
}

func uuid(value string) (pgtype.UUID, error) {
	var parsed pgtype.UUID
	if err := parsed.Scan(value); err != nil {
		return parsed, apperror.New(apperror.Validation, "ID must be a UUID")
	}
	return parsed, nil
}

func fromDB(row sqlc.Client) Client {
	var owner *string
	if row.UserID.Valid {
		value := row.UserID.String()
		owner = &value
	}
	return Client{ID: row.ID.String(), Name: row.Name, ClientID: row.ClientID, SecretKeyHash: row.SecretKeyHash,
		WebhookURL: row.WebhookUrl, WebhookSecret: row.WebhookSecret, AllowedOrigins: row.AllowedOrigins,
		IsActive: row.IsActive, CreatedAt: row.CreatedAt.Time.UTC(), UserID: owner}
}

func repositoryError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return apperror.New(apperror.NotFound, "Client application not found")
	}
	var postgres *pgconn.PgError
	if errors.As(err, &postgres) {
		switch postgres.Code {
		case "23503":
			return apperror.New(apperror.NotFound, "User not found")
		case "23505":
			return apperror.New(apperror.Conflict, "Client application already exists")
		}
	}
	return err
}
