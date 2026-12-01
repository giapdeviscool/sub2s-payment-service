package health

import (
	"context"
	"net/http"
	"time"

	"sub2s-payment-service/internal/util/apperror"
	"sub2s-payment-service/internal/util/httpx"
)

type Pinger interface{ Ping(context.Context) error }

type Handler struct{ db Pinger }

func NewHandler(db Pinger) *Handler { return &Handler{db: db} }

// Check reports database readiness.
// @Summary Check database readiness
// @Tags Health
// @Produce json
// @Success 200 {object} Health
// @Failure 503 {object} httpx.Envelope
// @Header all {string} X-Request-Id "Request identifier"
// @Router /health [get]
func (h *Handler) Check(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := h.db.Ping(ctx); err != nil {
		httpx.Error(w, r, apperror.New(apperror.Unavailable, "Database unavailable"))
		return
	}
	httpx.JSON(w, http.StatusOK, Health{Status: "ok"})
}
