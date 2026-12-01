package client_test

import (
	"context"
	"errors"
	"testing"

	"sub2s-payment-service/internal/identity"
	"sub2s-payment-service/internal/modules/client"
	"sub2s-payment-service/internal/util/apperror"
)

type guardRepository struct {
	client.Repository
	stored client.Client
}

func (r guardRepository) Get(context.Context, string) (client.Client, error) { return r.stored, nil }

func TestOwnershipFailsBeforeAnyMutation(t *testing.T) {
	owner, other := "00000000-0000-4000-8000-000000000001", "00000000-0000-4000-8000-000000000002"
	id := "00000000-0000-4000-8000-000000000003"
	service := client.NewService(guardRepository{stored: client.Client{ID: id, UserID: &owner}})
	actor := identity.User{ID: other, Username: "other", Role: identity.Developer}
	if _, err := service.Rotate(context.Background(), actor, id); code(err) != apperror.Forbidden {
		t.Fatalf("foreign rotate: %v", err)
	}
	if _, err := service.Update(context.Background(), actor, id, client.UpdateRequest{}); code(err) != apperror.Forbidden {
		t.Fatalf("foreign update: %v", err)
	}
	actor.ID = owner
	if _, err := service.Update(context.Background(), actor, id, client.UpdateRequest{UserID: &other}); code(err) != apperror.Forbidden {
		t.Fatalf("developer transfer: %v", err)
	}
	if _, err := service.Rotate(context.Background(), actor, "not-uuid"); code(err) != apperror.Validation {
		t.Fatalf("invalid ID: %v", err)
	}
}

func code(err error) apperror.Code {
	var business *apperror.Error
	if errors.As(err, &business) {
		return business.Code
	}
	return ""
}
