package httpx

import (
	"context"
	"encoding/json"
	"net/http"

	"sub2s-payment-service/internal/util/apperror"
)

type requestIDKey struct{}

func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey{}, id)
}

func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

type Envelope struct {
	Status     string `json:"status"`
	StatusCode int    `json:"statusCode"`
	Code       string `json:"code"`
	Message    string `json:"message"`
	Data       any    `json:"data"`
	RequestID  string `json:"requestId"`
}

// LegacyEnvelope is the response format used by dashboard endpoints.
type LegacyEnvelope struct {
	Status     string `json:"status" example:"success"`
	StatusCode int    `json:"statusCode" example:"200"`
	Message    string `json:"message"`
	Data       any    `json:"data"`
}

func JSON(w http.ResponseWriter, status int, body any) {
	// Encode before writing headers so encoding failures cannot produce a
	// successful status with a partial JSON document.
	payload, err := json.Marshal(body)
	if err != nil {
		status = http.StatusInternalServerError
		payload, _ = json.Marshal(Envelope{Status: "error", StatusCode: status, Code: string(apperror.Internal), Message: "Internal server error", RequestID: w.Header().Get("X-Request-Id")})
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(append(payload, '\n'))
}

func Success(w http.ResponseWriter, r *http.Request, status int, data any, message string) {
	JSON(w, status, Envelope{Status: "success", StatusCode: status, Code: "ok", Message: message, Data: data, RequestID: RequestID(r.Context())})
}

// LegacySuccess preserves the dashboard's existing envelope without client API fields.
func LegacySuccess(w http.ResponseWriter, status int, data any, message string) {
	JSON(w, status, LegacyEnvelope{Status: "success", StatusCode: status, Message: message, Data: data})
}
