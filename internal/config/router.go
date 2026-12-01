package config

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	_ "sub2s-payment-service/docs" // Register the generated Swagger specification.
	"sub2s-payment-service/internal/middleware"
	"sub2s-payment-service/internal/modules/health"
	"sub2s-payment-service/internal/util"
	"sub2s-payment-service/internal/util/apperror"
	"sub2s-payment-service/internal/util/httpx"
)

func NewRouter(db health.Pinger, logger *slog.Logger, maxBodyBytes int64, registrations ...func(chi.Router)) http.Handler {
	mux := util.NewRouter()
	health.RegisterRoutes(mux, health.NewHandler(db))
	mux.Get("/", serviceStatus)
	// mux.Get("/documentation", func(w http.ResponseWriter, r *http.Request) {
	// 	http.Redirect(w, r, "/documentation/index.html", http.StatusMovedPermanently)
	// })
	// swagger := httpSwagger.Handler(httpSwagger.URL("doc.json"))
	// mux.Get("/documentation/*", func(w http.ResponseWriter, r *http.Request) {
	// 	// Chi routes HEAD to GET without changing the method; http-swagger
	// 	// accepts only GET, so adapt HEAD for the documentation handler.
	// 	if r.Method == http.MethodHead {
	// 		r = r.Clone(r.Context())
	// 		r.Method = http.MethodGet
	// 	}
	// 	swagger.ServeHTTP(w, r)
	// })
	for _, register := range registrations {
		register(mux)
	}
	// Keep routing errors in the client envelope, before checking request size.
	router := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.RawPath
		if path == "" {
			path = r.URL.Path
		}
		matches := func(method string) bool {
			if mux.Match(chi.NewRouteContext(), method, path) {
				return true
			}
			return method == http.MethodHead && mux.Match(chi.NewRouteContext(), http.MethodGet, path)
		}
		if !matches(r.Method) {
			status, code, message := http.StatusNotFound, "not_found", "Route not found"
			var allowed []string
			for _, method := range []string{http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions, http.MethodConnect, http.MethodTrace} {
				if matches(method) {
					allowed = append(allowed, method)
				}
			}
			if len(allowed) != 0 {
				status, code, message = http.StatusMethodNotAllowed, "validation_error", "Method not allowed"
				w.Header().Set("Allow", strings.Join(allowed, ", "))
			}
			kind := "fail"
			httpx.JSON(w, status, httpx.Envelope{Status: kind, StatusCode: status, Code: code, Message: message, RequestID: httpx.RequestID(r.Context())})
			return
		}
		if r.ContentLength > maxBodyBytes {
			err := apperror.New(apperror.Validation, "Request body exceeds size limit")
			if strings.HasPrefix(r.URL.Path, "/api/v1/admin/") {
				httpx.LegacyError(w, err)
			} else {
				httpx.Error(w, r, err)
			}
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
		mux.ServeHTTP(w, r)
	})
	return middleware.RequestID(middleware.Logging(logger, middleware.Recovery(logger, router)))
}

// serviceStatus reports that the HTTP service is running.
// @Summary Service status
// @Description Returns the service message without checking the database. Use /health for database readiness.
// @Tags Health
// @Produce json
// @Success 200 {object} health.Health
// @Header 200 {string} X-Request-Id "Request identifier"
// @Router / [get]
func serviceStatus(w http.ResponseWriter, r *http.Request) {
	httpx.JSON(w, http.StatusOK, health.Health{Status: "ok", Message: "Centralized Payment Service is running"})
}
