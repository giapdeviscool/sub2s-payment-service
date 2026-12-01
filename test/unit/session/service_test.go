package session_test

import (
	"context"
	"errors"
	"testing"

	"sub2s-payment-service/internal/identity"
	"sub2s-payment-service/internal/modules/session"
	"sub2s-payment-service/internal/util/apperror"
)

type finder struct {
	user session.User
	err  error
}

func (r finder) FindByUsername(context.Context, string) (session.User, error) { return r.user, r.err }

type signer struct{ called *bool }

func (s signer) Sign(user identity.User) (string, error) { *s.called = true; return "signed", nil }

func TestLoginChecksCredentialsBeforeSigning(t *testing.T) {
	const hash = "$2b$10$7m3IzaSuPUe3WP/x2zpE..fS.vTPtCbrodAqv/yRpJ7TPOHyzvg4G"
	user := session.User{ID: "00000000-0000-4000-8000-000000000001", Username: "dev", PasswordHash: hash, Role: session.RoleClient}
	for _, test := range []struct {
		name, username, password string
		repo                     finder
		valid                    bool
	}{
		{"valid developer", "dev", "legacy-test-password", finder{user: user}, true},
		{"wrong password", "dev", "wrong", finder{user: user}, false},
		{"missing", "dev", "", finder{user: user}, false},
		{"unknown", "unknown", "wrong", finder{err: apperror.New(apperror.NotFound, "User not found")}, false},
		{"database failure", "dev", "wrong", finder{err: errors.New("db unavailable")}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			called := false
			service := session.NewService(test.repo, signer{called: &called})
			token, err := service.Login(context.Background(), test.username, test.password)
			if (err == nil) != test.valid || called != test.valid {
				t.Fatalf("valid=%t signed=%t error=%v", test.valid, called, err)
			}
			if test.valid && token != "signed" {
				t.Fatal("token missing")
			}
		})
	}
}
