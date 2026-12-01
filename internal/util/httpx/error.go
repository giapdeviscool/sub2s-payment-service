package httpx

import (
	"errors"
	"net/http"

	"sub2s-payment-service/internal/util/apperror"
)

func Error(w http.ResponseWriter, r *http.Request, err error) {
	status, code, message := ErrorDetails(err)
	kind := "fail"
	if status >= 500 {
		kind = "error"
	}
	JSON(w, status, Envelope{Status: kind, StatusCode: status, Code: string(code), Message: message, RequestID: RequestID(r.Context())})
}

func ErrorDetails(err error) (int, apperror.Code, string) {
	status, code, message := http.StatusInternalServerError, apperror.Internal, "Internal server error"
	var business *apperror.Error
	if errors.As(err, &business) {
		switch business.Code {
		case apperror.Validation:
			status = http.StatusBadRequest
		case apperror.Authentication:
			status = http.StatusUnauthorized
		case apperror.Forbidden:
			status = http.StatusForbidden
		case apperror.NotFound:
			status = http.StatusNotFound
		case apperror.Conflict, apperror.IdempotencyMismatch, apperror.RequestInProgress:
			status = http.StatusConflict
		case apperror.RateLimited:
			status = http.StatusTooManyRequests
		case apperror.Unavailable:
			status = http.StatusServiceUnavailable
		}
		if status < 500 {
			code, message = business.Code, business.Message
		}
		if status == http.StatusServiceUnavailable {
			code, message = apperror.Unavailable, "Service unavailable"
		}
	}
	return status, code, message
}

func LegacyError(w http.ResponseWriter, err error) {
	status, _, message := ErrorDetails(err)
	kind := "fail"
	if status >= 500 {
		kind = "error"
	}
	JSON(w, status, LegacyEnvelope{Status: kind, StatusCode: status, Message: message, Data: nil})
}
