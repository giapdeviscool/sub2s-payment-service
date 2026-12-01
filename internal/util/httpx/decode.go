package httpx

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"

	"sub2s-payment-service/internal/util/apperror"
)

// DecodeJSON rejects empty bodies, unknown fields and trailing JSON values.
// Webhook handlers must read bounded raw bytes and verify before decoding.
func DecodeJSON(w http.ResponseWriter, r *http.Request, destination any, maxBytes int64) error {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return apperror.New(apperror.Validation, "Content-Type must be application/json")
	}
	if maxBytes <= 0 {
		return apperror.New(apperror.Internal, "Invalid request body limit")
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBytes))
	// Decode via RawMessage to reject JSON null (which leaves a struct unchanged).
	var raw json.RawMessage
	if err := decoder.Decode(&raw); err != nil {
		return apperror.New(apperror.Validation, "Request body must contain valid JSON within the size limit")
	}
	if string(raw) == "null" {
		return apperror.New(apperror.Validation, "Request body must not be null")
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return apperror.New(apperror.Validation, "Request body must contain exactly one JSON value")
	}
	// A second decoder preserves strict field checking after validating the body.
	strict := json.NewDecoder(bytes.NewReader(raw))
	strict.DisallowUnknownFields()
	if err := strict.Decode(destination); err != nil {
		return apperror.New(apperror.Validation, "Request body contains invalid fields")
	}
	return nil
}
