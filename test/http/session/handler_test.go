package session_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"sub2s-payment-service/internal/modules/session"
	"sub2s-payment-service/internal/util/apperror"
)

type login struct{ err error }

func (s login) Login(context.Context, string, string) (string, error) { return "test-token", s.err }

func TestLoginLegacyEnvelope(t *testing.T) {
	for _, test := range []struct {
		body   string
		err    error
		status int
	}{
		{`{"username":"admin","password":"private-value"}`, nil, 200},
		{`{"username":"admin","password":"private-value"}`, apperror.New(apperror.Authentication, "Sai tên đăng nhập hoặc mật khẩu"), 401},
		{`{"username":"admin","password":"private-value"}`, errors.New("private-value"), 500},
		{`{"unknown":true}`, nil, 400},
		{`{}`, nil, 400},
		{`{"username":"admin"}`, nil, 400},
		{`{"username":"admin","password":null}`, nil, 400},
		{`null`, nil, 400},
	} {
		handler := session.NewHandler(login{err: test.err}, 1024)
		request := httptest.NewRequest("POST", "/api/v1/admin/login", strings.NewReader(test.body))
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		handler.Login(response, request)
		var body map[string]any
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if response.Code != test.status || len(body) != 4 || response.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("legacy login: %s", response.Body.String())
		}
		if strings.Contains(response.Body.String(), "private-value") {
			t.Fatal("login leaked password or internal cause")
		}
	}
}
