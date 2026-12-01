package client

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"unicode/utf8"

	"sub2s-payment-service/internal/identity"
	"sub2s-payment-service/internal/security"
	"sub2s-payment-service/internal/util/apperror"
)

type OwnedClient struct {
	Client        Client
	OwnerUsername *string
}
type Repository interface {
	Create(context.Context, Client) (Client, error)
	Get(context.Context, string) (Client, error)
	GetByCredential(context.Context, string) (Client, error)
	List(context.Context, identity.User) ([]OwnedClient, error)
	Update(context.Context, string, identity.User, UpdateRequest) (Client, error)
	Rotate(context.Context, string, identity.User, string) (Client, error)
	UserExists(context.Context, string) (bool, error)
}

type Service struct{ repo Repository }

func NewService(repo Repository) *Service { return &Service{repo: repo} }

func (s *Service) Create(ctx context.Context, actor identity.User, request CreateRequest) (Created, error) {
	if !actor.Valid() {
		return Created{}, apperror.New(apperror.Authentication, "Authentication required")
	}
	if err := validateName(request.Name); err != nil {
		return Created{}, err
	}
	if err := validateURL(request.WebhookURL, false); err != nil {
		return Created{}, err
	}
	if err := validateOrigins(request.AllowedOrigins); err != nil {
		return Created{}, err
	}
	ownerID := actor.ID
	// Match the legacy create behavior: developers always own what they create.
	if actor.Role == identity.Admin && request.UserID != nil && *request.UserID != "" {
		ownerID = *request.UserID
	}
	if err := s.checkOwner(ctx, ownerID); err != nil {
		return Created{}, err
	}
	credentials := security.NewCredentials()
	hash, err := security.HashPassword(credentials.SecretKey)
	if err != nil {
		return Created{}, err
	}
	origins := request.AllowedOrigins
	if origins == nil {
		origins = []string{}
	}
	client, err := s.repo.Create(ctx, Client{ID: security.NewUUID(), Name: request.Name, ClientID: credentials.ClientID,
		SecretKeyHash: hash, WebhookURL: request.WebhookURL, WebhookSecret: credentials.WebhookSecret,
		AllowedOrigins: origins, IsActive: true, UserID: &ownerID})
	if err != nil {
		return Created{}, err
	}
	return Created{View: view(client), SecretKey: credentials.SecretKey, WebhookSecret: credentials.WebhookSecret}, nil
}

func (s *Service) List(ctx context.Context, actor identity.User) ([]Listed, error) {
	if !actor.Valid() {
		return nil, apperror.New(apperror.Authentication, "Authentication required")
	}
	clients, err := s.repo.List(ctx, actor)
	if err != nil {
		return nil, err
	}
	result := make([]Listed, 0, len(clients))
	for _, item := range clients {
		entry := Listed{View: view(item.Client), CreatedAt: item.Client.CreatedAt.UTC().Format("2006-01-02T15:04:05.000Z")}
		if actor.Role == identity.Admin {
			var owner *Owner
			if item.OwnerUsername != nil {
				owner = &Owner{Username: *item.OwnerUsername}
			}
			entry.User = &owner
		}
		result = append(result, entry)
	}
	return result, nil
}

func (s *Service) Update(ctx context.Context, actor identity.User, id string, request UpdateRequest) (View, error) {
	if _, err := s.managed(ctx, actor, id); err != nil {
		return View{}, err
	}
	if request.UserID != nil && actor.Role != identity.Admin {
		return View{}, apperror.New(apperror.Forbidden, "Từ chối truy cập. Chỉ quản trị viên mới được phép chuyển quyền sở hữu ứng dụng.")
	}
	if request.Name != nil {
		if err := validateName(*request.Name); err != nil {
			return View{}, err
		}
	}
	if request.WebhookURL != nil {
		if err := validateURL(*request.WebhookURL, false); err != nil {
			return View{}, err
		}
	}
	if request.AllowedOrigins != nil {
		if err := validateOrigins(*request.AllowedOrigins); err != nil {
			return View{}, err
		}
	}
	if request.UserID != nil {
		if err := s.checkOwner(ctx, *request.UserID); err != nil {
			return View{}, err
		}
	}
	updated, err := s.repo.Update(ctx, id, actor, request)
	return view(updated), err
}

func (s *Service) Rotate(ctx context.Context, actor identity.User, id string) (Rotated, error) {
	if _, err := s.managed(ctx, actor, id); err != nil {
		return Rotated{}, err
	}
	secret := security.NewSecretKey()
	hash, err := security.HashPassword(secret)
	if err != nil {
		return Rotated{}, err
	}
	updated, err := s.repo.Rotate(ctx, id, actor, hash)
	if err != nil {
		return Rotated{}, err
	}
	return Rotated{ID: updated.ID, Name: updated.Name, ClientID: updated.ClientID, SecretKey: secret}, nil
}

func (s *Service) Authenticate(ctx context.Context, credentialID, secret string) (identity.Client, error) {
	client, err := s.repo.GetByCredential(ctx, credentialID)
	if err != nil {
		var business *apperror.Error
		if errors.As(err, &business) && business.Code == apperror.NotFound {
			return identity.Client{}, apperror.New(apperror.Authentication, "Ứng dụng Client không tồn tại hoặc đã bị vô hiệu hóa trên cổng thanh toán.")
		}
		return identity.Client{}, err
	}
	if !client.IsActive {
		return identity.Client{}, apperror.New(apperror.Authentication, "Ứng dụng Client không tồn tại hoặc đã bị vô hiệu hóa trên cổng thanh toán.")
	}
	if !security.VerifyPassword(client.SecretKeyHash, secret) {
		return identity.Client{}, apperror.New(apperror.Authentication, "Mã bí mật Secret Key kết nối không chính xác.")
	}
	return identity.Client{ID: client.ID, CredentialID: client.ClientID}, nil
}

func (s *Service) managed(ctx context.Context, actor identity.User, id string) (Client, error) {
	if !actor.Valid() {
		return Client{}, apperror.New(apperror.Authentication, "Authentication required")
	}
	if !security.ValidUUID(id) {
		return Client{}, apperror.New(apperror.Validation, "Client ID must be a UUID")
	}
	client, err := s.repo.Get(ctx, id)
	if err != nil {
		return Client{}, err
	}
	if !actor.CanManage(client.UserID) {
		return Client{}, apperror.New(apperror.Forbidden, "Từ chối truy cập. Bạn không sở hữu ứng dụng khách này.")
	}
	return client, nil
}

func (s *Service) checkOwner(ctx context.Context, id string) error {
	if !security.ValidUUID(id) {
		return apperror.New(apperror.Validation, "User ID must be a UUID")
	}
	exists, err := s.repo.UserExists(ctx, id)
	if err != nil {
		return err
	}
	if !exists {
		return apperror.New(apperror.NotFound, "User with ID "+id+" not found")
	}
	return nil
}

func validateName(name string) error {
	if strings.TrimSpace(name) == "" || utf8.RuneCountInString(name) > 100 {
		return apperror.New(apperror.Validation, "Client name must contain 1–100 characters")
	}
	return nil
}

func validateURL(value string, origin bool) error {
	u, err := url.Parse(value)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.Fragment != "" || strings.ContainsAny(value, "\r\n") {
		return apperror.New(apperror.Validation, "URL must be an absolute HTTP or HTTPS URL without credentials or fragment")
	}
	if origin && (u.Path != "" || u.RawQuery != "" || u.ForceQuery) {
		return apperror.New(apperror.Validation, "Allowed origin must contain only scheme and host")
	}
	if !origin && utf8.RuneCountInString(value) > 255 {
		return apperror.New(apperror.Validation, "Webhook URL must not exceed 255 characters")
	}
	return nil
}

func validateOrigins(origins []string) error {
	for _, origin := range origins {
		if err := validateURL(origin, true); err != nil {
			return err
		}
	}
	return nil
}
