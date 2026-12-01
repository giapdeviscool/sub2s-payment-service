package client

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func RegisterRoutes(router chi.Router, handler *Handler, sessionAuth func(http.Handler) http.Handler) {
	protected := router.With(sessionAuth)
	protected.Post("/api/v1/admin/clients", handler.Create)
	protected.Get("/api/v1/admin/clients", handler.List)
	protected.Put("/api/v1/admin/clients/{id}", handler.Update)
	protected.Post("/api/v1/admin/clients/{id}/regenerate-key", handler.Rotate)
}
