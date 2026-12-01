package httpx_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"sub2s-payment-service/internal/util/apperror"
	"sub2s-payment-service/internal/util/httpx"
)

func TestStrictBoundedJSON(t *testing.T) {
	for _, test := range []struct {
		name, body, contentType string
		limit                   int64
		valid                   bool
	}{
		{"valid", `{"name":"plan"}`, "application/json; charset=utf-8", 64, true},
		{"empty", "", "application/json", 64, false},
		{"null", "null", "application/json", 64, false},
		{"unknown", `{"secret":"x"}`, "application/json", 64, false},
		{"trailing value", `{"name":"a"} {}`, "application/json", 64, false},
		{"trailing garbage", `{"name":"a"} nope`, "application/json", 64, false},
		{"oversized", `{"name":"too long"}`, "application/json", 8, false},
		{"oversized whitespace", `{"name":"a"}` + strings.Repeat(" ", 128), "application/json", 64, false},
		{"wrong type", `{"name":5}`, "application/json", 64, false},
		{"wrong content type", `{"name":"a"}`, "text/plain", 64, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest("POST", "/", strings.NewReader(test.body))
			request.Header.Set("Content-Type", test.contentType)
			var input struct {
				Name string `json:"name"`
			}
			err := httpx.DecodeJSON(httptest.NewRecorder(), request, &input, test.limit)
			if (err == nil) != test.valid {
				t.Fatalf("valid=%t, error=%v", test.valid, err)
			}
		})
	}
}

func TestErrorMappingAndRedaction(t *testing.T) {
	for _, test := range []struct {
		err    error
		status int
		code   string
	}{
		{fmt.Errorf("wrapped: %w", apperror.New(apperror.NotFound, "Plan not found")), 404, "not_found"},
		{apperror.New(apperror.Authentication, "Authentication failed"), 401, "authentication_error"},
		{apperror.New(apperror.Forbidden, "Access denied"), 403, "forbidden"},
		{apperror.New(apperror.IdempotencyMismatch, "Request changed"), 409, "idempotency_mismatch"},
		{apperror.New(apperror.RequestInProgress, "Request processing"), 409, "request_in_progress"},
		{apperror.New(apperror.RateLimited, "Too many requests"), 429, "rate_limited"},
		{apperror.New(apperror.Internal, "private-secret"), 500, "internal_error"},
		{errors.New("private-secret"), 500, "internal_error"},
	} {
		response := httptest.NewRecorder()
		request := httptest.NewRequest("GET", "/", nil).WithContext(httpx.WithRequestID(context.Background(), "request-123"))
		httpx.Error(response, request, test.err)
		var body httpx.Envelope
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if response.Code != test.status || body.Code != test.code || body.RequestID != "request-123" || body.Data != nil {
			t.Fatalf("unexpected error envelope: %s", response.Body.String())
		}
		if strings.Contains(response.Body.String(), "private-secret") {
			t.Fatal("internal error leaked")
		}
	}
}

func TestResponseFormatsAndEncodingFailure(t *testing.T) {
	request := httptest.NewRequest("GET", "/", nil)
	response := httptest.NewRecorder()
	httpx.Success(response, request, http.StatusCreated, map[string]string{"id": "one"}, "Created")
	if response.Code != 201 || !strings.Contains(response.Body.String(), `"code":"ok"`) {
		t.Fatal(response.Body.String())
	}
	legacy := httptest.NewRecorder()
	httpx.LegacySuccess(legacy, 201, map[string]string{"id": "one"}, "Created")
	if strings.Contains(legacy.Body.String(), `"code"`) || strings.Contains(legacy.Body.String(), `"requestId"`) {
		t.Fatal("legacy dashboard envelope changed")
	}
	broken := httptest.NewRecorder()
	httpx.JSON(broken, 200, make(chan int))
	if broken.Code != 500 || !json.Valid(broken.Body.Bytes()) {
		t.Fatal("encoding failure emitted partial/successful response")
	}
}
