package client

import (
	"context"
	"net/http"

	"sub2s-payment-service/internal/identity"
	"sub2s-payment-service/internal/util/apperror"
	"sub2s-payment-service/internal/util/httpx"
)

type ManagementService interface {
	Create(context.Context, identity.User, CreateRequest) (Created, error)
	List(context.Context, identity.User) ([]Listed, error)
	Update(context.Context, identity.User, string, UpdateRequest) (View, error)
	Rotate(context.Context, identity.User, string) (Rotated, error)
}

type Handler struct {
	service      ManagementService
	maxBodyBytes int64
}

func NewHandler(service ManagementService, maxBodyBytes int64) *Handler {
	return &Handler{service: service, maxBodyBytes: maxBodyBytes}
}

func actor(w http.ResponseWriter, r *http.Request) (identity.User, bool) {
	w.Header().Set("Cache-Control", "no-store")
	user, ok := identity.UserFrom(r.Context())
	if !ok {
		httpx.LegacyError(w, apperror.New(apperror.Authentication, "Authentication required"))
	}
	return user, ok
}

// Create registers a client application.
// @Summary Register a client application
// @Description Developers own applications they create. Admins may assign userId. Save secretKey and webhookSecret from this response; they are not returned by list/update.
// @Tags Clients
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param request body CreateRequest true "Client application"
// @Success 201 {object} httpx.LegacyEnvelope{data=Created}
// @Failure 400,401,404,500 {object} httpx.LegacyEnvelope
// @Header all {string} X-Request-Id "Request identifier"
// @Router /api/v1/admin/clients [post]
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	user, ok := actor(w, r)
	if !ok {
		return
	}
	var request CreateRequest
	if err := httpx.DecodeJSON(w, r, &request, h.maxBodyBytes); err != nil {
		httpx.LegacyError(w, err)
		return
	}
	result, err := h.service.Create(r.Context(), user, request)
	if err != nil {
		httpx.LegacyError(w, err)
		return
	}
	httpx.LegacySuccess(w, http.StatusCreated, result, "Client application registered successfully. Save the credentials securely.")
}

// List returns applications visible to the current user.
// @Summary List client applications
// @Description Admins see all applications with owner details. Developers see only their applications; the user field is omitted. Credentials are not returned.
// @Tags Clients
// @Security BearerAuth
// @Produce json
// @Success 200 {object} httpx.LegacyEnvelope{data=ListResponse}
// @Failure 401,500 {object} httpx.LegacyEnvelope
// @Header all {string} X-Request-Id "Request identifier"
// @Router /api/v1/admin/clients [get]
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	user, ok := actor(w, r)
	if !ok {
		return
	}
	result, err := h.service.List(r.Context(), user)
	if err != nil {
		httpx.LegacyError(w, err)
		return
	}
	httpx.LegacySuccess(w, http.StatusOK, ListResponse{Clients: result}, "Clients retrieved successfully")
}

// Update changes a client application owned by the current user or managed by an admin.
// @Summary Update a client application
// @Description Only owners/admins can update an application; only admins can change userId. Omitted fields are preserved and null values are rejected. The path id is the internal UUID, not the public clientId credential.
// @Tags Clients
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path string true "Internal client application UUID" Format(uuid)
// @Param request body UpdateRequest true "Fields to update"
// @Success 200 {object} httpx.LegacyEnvelope{data=View}
// @Failure 400,401,403,404,500 {object} httpx.LegacyEnvelope
// @Header all {string} X-Request-Id "Request identifier"
// @Router /api/v1/admin/clients/{id} [put]
func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	user, ok := actor(w, r)
	if !ok {
		return
	}
	var request UpdateRequest
	if err := httpx.DecodeJSON(w, r, &request, h.maxBodyBytes); err != nil {
		httpx.LegacyError(w, err)
		return
	}
	result, err := h.service.Update(r.Context(), user, r.PathValue("id"), request)
	if err != nil {
		httpx.LegacyError(w, err)
		return
	}
	httpx.LegacySuccess(w, http.StatusOK, result, "Client application updated successfully.")
}

// Rotate replaces a client application's secret key.
// @Summary Regenerate a client secret key
// @Description Only owners/admins can rotate the key. The previous secret stops working immediately. Save the new secretKey from this response. The path id is the internal UUID.
// @Tags Clients
// @Security BearerAuth
// @Produce json
// @Param id path string true "Internal client application UUID" Format(uuid)
// @Success 200 {object} httpx.LegacyEnvelope{data=Rotated}
// @Failure 400,401,403,404,500 {object} httpx.LegacyEnvelope
// @Header all {string} X-Request-Id "Request identifier"
// @Router /api/v1/admin/clients/{id}/regenerate-key [post]
func (h *Handler) Rotate(w http.ResponseWriter, r *http.Request) {
	user, ok := actor(w, r)
	if !ok {
		return
	}
	result, err := h.service.Rotate(r.Context(), user, r.PathValue("id"))
	if err != nil {
		httpx.LegacyError(w, err)
		return
	}
	httpx.LegacySuccess(w, http.StatusOK, result, "New Client Secret Key generated successfully. Save it safely.")
}
