package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
	"go.uber.org/fx/fxtest"

	"github.com/jethroTLOU/tokigura/internal/core/apperr"
)

type stubHealthChecker struct {
	err error
}

func (s stubHealthChecker) Ping(_ context.Context) error {
	return s.err
}

func TestHealthEndpoint(t *testing.T) {
	t.Run("healthy returns 200 ok", func(t *testing.T) {
		e, _, err := New(Params{
			Lifecycle:   fxtest.NewLifecycle(t),
			Config:      Config{Addr: "127.0.0.1:0"},
			HealthCheck: stubHealthChecker{},
		})
		if err != nil {
			t.Fatalf("New: %v", err)
		}

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/health", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
		}

		var body map[string]string
		if unmarshalErr := json.Unmarshal(rec.Body.Bytes(), &body); unmarshalErr != nil {
			t.Fatalf("unmarshal body: %v", unmarshalErr)
		}
		if body["status"] != "ok" {
			t.Errorf("status field = %q, want %q", body["status"], "ok")
		}
	})

	t.Run("unhealthy returns 503 with request_id", func(t *testing.T) {
		e, _, err := New(Params{
			Lifecycle:   fxtest.NewLifecycle(t),
			Config:      Config{Addr: "127.0.0.1:0"},
			HealthCheck: stubHealthChecker{err: errors.New("db down")},
		})
		if err != nil {
			t.Fatalf("New: %v", err)
		}

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/health", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf(
				"status = %d, want %d (body: %s)",
				rec.Code,
				http.StatusServiceUnavailable,
				rec.Body.String(),
			)
		}

		var body errorResponse
		if unmarshalErr := json.Unmarshal(rec.Body.Bytes(), &body); unmarshalErr != nil {
			t.Fatalf("unmarshal body: %v", unmarshalErr)
		}
		if body.Code != codeInternalError {
			t.Errorf("code = %q, want %q", body.Code, codeInternalError)
		}
		if body.RequestID == "" {
			t.Error("expected non-empty request_id")
		}
	})
}

func TestErrorHandler(t *testing.T) {
	e, api, err := New(Params{
		Lifecycle: fxtest.NewLifecycle(t),
		Config:    Config{Addr: "127.0.0.1:0"},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	api.GET("/validation", func(_ *echo.Context) error {
		return apperr.Validation("VALIDATION_FAILED", "validation failed", map[string]any{
			"email": "invalid email format",
		})
	})
	api.GET("/unauthorized", func(_ *echo.Context) error {
		return apperr.Unauthorized("AUTH_INVALID_TOKEN", "invalid token")
	})
	api.GET("/unhandled", func(_ *echo.Context) error {
		return errors.New("secret db detail")
	})
	api.HEAD("/head-error", func(_ *echo.Context) error {
		return apperr.Unauthorized("AUTH_INVALID_TOKEN", "invalid token")
	})

	t.Run("validation returns 422 with details and request_id", func(t *testing.T) {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/validation", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnprocessableEntity)
		}

		var body errorResponse
		if unmarshalErr := json.Unmarshal(rec.Body.Bytes(), &body); unmarshalErr != nil {
			t.Fatalf("unmarshal body: %v", unmarshalErr)
		}
		if body.Code != "VALIDATION_FAILED" {
			t.Errorf("code = %q, want VALIDATION_FAILED", body.Code)
		}
		if body.Message != "validation failed" {
			t.Errorf("message = %q, want %q", body.Message, "validation failed")
		}
		if body.Details["email"] != "invalid email format" {
			t.Errorf("details = %v, want email error", body.Details)
		}
		if body.RequestID == "" {
			t.Error("expected non-empty request_id")
		}
	})

	t.Run("unauthorized returns 401", func(t *testing.T) {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/unauthorized", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
		}

		var body errorResponse
		if unmarshalErr := json.Unmarshal(rec.Body.Bytes(), &body); unmarshalErr != nil {
			t.Fatalf("unmarshal body: %v", unmarshalErr)
		}
		if body.Code != "AUTH_INVALID_TOKEN" {
			t.Errorf("code = %q, want AUTH_INVALID_TOKEN", body.Code)
		}
	})

	t.Run("unhandled error returns 500 without leaking raw message", func(t *testing.T) {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/unhandled", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
		}
		if strings.Contains(rec.Body.String(), "secret db detail") {
			t.Fatalf("response leaked internal error: %s", rec.Body.String())
		}

		var body errorResponse
		if unmarshalErr := json.Unmarshal(rec.Body.Bytes(), &body); unmarshalErr != nil {
			t.Fatalf("unmarshal body: %v", unmarshalErr)
		}
		if body.Code != codeInternalError {
			t.Errorf("code = %q, want %q", body.Code, codeInternalError)
		}
	})

	t.Run("HEAD error returns empty body with status code", func(t *testing.T) {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodHead, "/api/head-error", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
		}
		if rec.Body.Len() != 0 {
			t.Errorf("HEAD body = %q, want empty", rec.Body.String())
		}
	})
}
