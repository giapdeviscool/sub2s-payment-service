package util

import (
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// NewRouter creates a Chi router with HEAD fallback to GET handlers.
func NewRouter() *chi.Mux {
	router := chi.NewRouter()
	router.Use(middleware.GetHead)
	return router
}
