package session

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"sub2s-payment-service/internal/identity"
	"sub2s-payment-service/internal/security"
	"sub2s-payment-service/internal/util/apperror"
)

type UserFinder interface {
	FindByUsername(context.Context, string) (User, error)
}
type TokenSigner interface {
	Sign(identity.User) (string, error)
}
type AdminRepository interface {
	UserFinder
	CreateAdmin(context.Context, User) (bool, error)
	ResetAdminPassword(context.Context, string, string) (bool, error)
}

type Service struct {
	repo   UserFinder
	tokens TokenSigner
}

func NewService(repo UserFinder, tokens TokenSigner) *Service {
	return &Service{repo: repo, tokens: tokens}
}

func (s *Service) Login(ctx context.Context, username, password string) (string, error) {
	if username == "" || password == "" {
		return "", apperror.New(apperror.Authentication, "Missing admin username or password")
	}
	user, err := s.repo.FindByUsername(ctx, username)
	var business *apperror.Error
	if errors.As(err, &business) && business.Code == apperror.NotFound {
		return "", apperror.New(apperror.Authentication, "Sai tên đăng nhập hoặc mật khẩu")
	}
	if err != nil {
		return "", err
	}
	if !security.VerifyPassword(user.PasswordHash, password) {
		return "", apperror.New(apperror.Authentication, "Sai tên đăng nhập hoặc mật khẩu")
	}
	return s.tokens.Sign(identity.User{ID: user.ID, Username: user.Username, Role: identity.Role(user.Role)})
}

// SeedAdmin creates a missing admin. An existing password is only reset when
// explicitly requested; a developer account is never promoted by seeding.
func SeedAdmin(ctx context.Context, repo AdminRepository, username, password string, reset bool) (bool, error) {
	if strings.TrimSpace(username) == "" || utf8.RuneCountInString(username) > 100 {
		return false, apperror.New(apperror.Validation, "Admin username must contain 1–100 characters")
	}
	hash, err := security.HashPassword(password)
	if err != nil {
		return false, err
	}
	created, err := repo.CreateAdmin(ctx, User{ID: security.NewUUID(), Username: username, PasswordHash: hash, Role: RoleAdmin})
	if err != nil || created {
		return created, err
	}
	user, err := repo.FindByUsername(ctx, username)
	if err != nil {
		return false, err
	}
	if user.Role != RoleAdmin {
		return false, apperror.New(apperror.Conflict, "Seed username belongs to a non-admin account")
	}
	if !reset {
		return false, nil
	}
	changed, err := repo.ResetAdminPassword(ctx, username, hash)
	if err == nil && !changed {
		return false, apperror.New(apperror.Conflict, "Admin account changed while seeding")
	}
	return changed, err
}
