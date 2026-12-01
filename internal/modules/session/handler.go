package session

import (
	"context"
	"net/http"

	"sub2s-payment-service/internal/util/apperror"
	"sub2s-payment-service/internal/util/httpx"
)

type LoginService interface {
	Login(context.Context, string, string) (string, error)
}
type Handler struct {
	service      LoginService
	maxBodyBytes int64
}

func NewHandler(service LoginService, maxBodyBytes int64) *Handler {
	return &Handler{service: service, maxBodyBytes: maxBodyBytes}
}

// Login creates a dashboard session.
// @Summary Dashboard login
// @Description Returns an RS256 JWT valid for 24 hours in data.token. Use it as Bearer <token> in Authorize.
// @Tags Session
// @Accept json
// @Produce json
// @Param request body LoginRequest true "Dashboard credentials"
// @Success 200 {object} httpx.LegacyEnvelope{data=LoginResponse}
// @Failure 400,401,500 {object} httpx.LegacyEnvelope
// @Header all {string} X-Request-Id "Request identifier"
// @Router /api/v1/admin/login [post]
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var request LoginRequest
	if err := httpx.DecodeJSON(w, r, &request, h.maxBodyBytes); err != nil {
		httpx.LegacyError(w, err)
		return
	}
	if request.Username == nil || request.Password == nil {
		httpx.LegacyError(w, apperror.New(apperror.Validation, "Request validation failed"))
		return
	}
	token, err := h.service.Login(r.Context(), *request.Username, *request.Password)
	if err != nil {
		httpx.LegacyError(w, err)
		return
	}
	httpx.LegacySuccess(w, http.StatusOK, LoginResponse{Token: token}, "Logged in successfully")
}
