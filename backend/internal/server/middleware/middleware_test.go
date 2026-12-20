package middleware

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
	"uuid"

	"github.com/labstack/echo/v5"

	"github.com/jethroTLOU/tokigura/internal/core/apperr"
	"github.com/jethroTLOU/tokigura/internal/core/domain"
	"github.com/jethroTLOU/tokigura/internal/core/jwt"
	"github.com/jethroTLOU/tokigura/internal/core/logger"
)

func assertAppError(t *testing.T, err error, wantKind apperr.Kind, wantCode string) {
	t.Helper()

	var appErr *apperr.AppError
	if !errors.As(err, &appErr) {
		t.Fatalf("error = %T (%v), want *apperr.AppError", err, err)
	}
	if appErr.Kind != wantKind {
		t.Errorf("appErr.Kind = %v, want %v", appErr.Kind, wantKind)
	}
	if appErr.Code != wantCode {
		t.Errorf("appErr.Code = %q, want %q", appErr.Code, wantCode)
	}
}

func TestAuthMiddlewareRequired(t *testing.T) {
	tokens, err := jwt.NewService(jwt.Config{
		Secret:         "middleware-test-secret-at-least-32-chars",
		Issuer:         "tokigura-test",
		AccessTokenTTL: time.Minute,
	})
	if err != nil {
		t.Fatalf("jwt.NewService: %v", err)
	}

	mw := NewAuthMiddleware(tokens)
	userID := uuid.NewV7()
	validToken, err := tokens.GenerateAccessToken(userID, domain.RoleAdmin)
	if err != nil {
		t.Fatalf("GenerateAccessToken: %v", err)
	}

	e := echo.New()

	t.Run("missing header", func(t *testing.T) {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/test", nil)
		c := e.NewContext(req, httptest.NewRecorder())

		handlerErr := mw.Required(func(_ *echo.Context) error {
			t.Fatal("next handler should not be called")
			return nil
		})(c)
		assertAppError(t, handlerErr, apperr.KindUnauthorized, "AUTH_MISSING_TOKEN")
	})

	t.Run("wrong prefix", func(t *testing.T) {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/test", nil)
		req.Header.Set(echo.HeaderAuthorization, "Basic "+validToken)
		c := e.NewContext(req, httptest.NewRecorder())

		handlerErr := mw.Required(func(_ *echo.Context) error {
			t.Fatal("next handler should not be called")
			return nil
		})(c)
		assertAppError(t, handlerErr, apperr.KindUnauthorized, "AUTH_MISSING_TOKEN")
	})

	t.Run("invalid token", func(t *testing.T) {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/test", nil)
		req.Header.Set(echo.HeaderAuthorization, "Bearer invalid.jwt.token")
		c := e.NewContext(req, httptest.NewRecorder())

		handlerErr := mw.Required(func(_ *echo.Context) error {
			t.Fatal("next handler should not be called")
			return nil
		})(c)
		assertAppError(t, handlerErr, apperr.KindUnauthorized, "AUTH_INVALID_TOKEN")
	})

	t.Run("valid token sets context values and logger user id", func(t *testing.T) {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/test", nil)
		req.Header.Set(echo.HeaderAuthorization, "Bearer "+validToken)
		c := e.NewContext(req, httptest.NewRecorder())

		called := false
		handlerErr := mw.Required(func(nextCtx *echo.Context) error {
			called = true

			gotID, ok := GetUserID(nextCtx)
			if !ok || gotID != userID {
				t.Errorf("GetUserID = (%s, %v), want (%s, true)", gotID, ok, userID)
			}

			gotRole, ok := GetUserRole(nextCtx)
			if !ok || gotRole != domain.RoleAdmin {
				t.Errorf("GetUserRole = (%s, %v), want (%s, true)", gotRole, ok, domain.RoleAdmin)
			}

			logUserID, ok := logger.UserID(nextCtx.Request().Context())
			if !ok || logUserID != userID.String() {
				t.Errorf(
					"logger.UserID = (%q, %v), want (%q, true)",
					logUserID,
					ok,
					userID.String(),
				)
			}

			return nil
		})(c)
		if handlerErr != nil {
			t.Fatalf("unexpected error: %v", handlerErr)
		}
		if !called {
			t.Fatal("expected next handler to be called")
		}
	})
}

func TestAuthMiddlewareRequireRole(t *testing.T) {
	mw := NewAuthMiddleware(nil)
	e := echo.New()

	t.Run("missing role returns unauthorized", func(t *testing.T) {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/admin", nil)
		c := e.NewContext(req, httptest.NewRecorder())

		handlerErr := mw.RequireRole(domain.RoleAdmin)(func(_ *echo.Context) error {
			t.Fatal("next handler should not be called")
			return nil
		})(c)
		assertAppError(t, handlerErr, apperr.KindUnauthorized, "AUTH_UNAUTHORIZED")
	})

	t.Run("disallowed role returns forbidden", func(t *testing.T) {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/admin", nil)
		c := e.NewContext(req, httptest.NewRecorder())
		c.Set(ctxKeyUserRole, domain.RoleUser)

		handlerErr := mw.RequireRole(domain.RoleAdmin)(func(_ *echo.Context) error {
			t.Fatal("next handler should not be called")
			return nil
		})(c)
		assertAppError(t, handlerErr, apperr.KindForbidden, "AUTH_INSUFFICIENT_PERMISSIONS")
	})

	t.Run("allowed role passes", func(t *testing.T) {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/admin", nil)
		c := e.NewContext(req, httptest.NewRecorder())
		c.Set(ctxKeyUserRole, domain.RoleAdmin)

		called := false
		handlerErr := mw.RequireRole(domain.RoleAdmin)(func(_ *echo.Context) error {
			called = true
			return nil
		})(c)
		if handlerErr != nil {
			t.Fatalf("unexpected error: %v", handlerErr)
		}
		if !called {
			t.Fatal("expected next handler to be called")
		}
	})
}

func TestCSRFMiddleware(t *testing.T) {
	mw, err := NewCSRFMiddleware([]string{"http://localhost:5173"})
	if err != nil {
		t.Fatalf("NewCSRFMiddleware: %v", err)
	}

	e := echo.New()

	t.Run("invalid trusted origin returns error", func(t *testing.T) {
		if _, initErr := NewCSRFMiddleware([]string{"not a valid origin"}); initErr == nil {
			t.Fatal("expected error for invalid trusted origin")
		}
	})

	t.Run("cross-site POST rejected", func(t *testing.T) {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/auth/refresh", nil)
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		req.Header.Set(echo.HeaderOrigin, "https://evil.example")
		c := e.NewContext(req, httptest.NewRecorder())

		handlerErr := mw.Protect(func(_ *echo.Context) error {
			t.Fatal("next handler should not be called")
			return nil
		})(c)
		assertAppError(t, handlerErr, apperr.KindForbidden, "CSRF_REJECTED")
	})

	t.Run("trusted origin POST allowed", func(t *testing.T) {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/auth/refresh", nil)
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		req.Header.Set(echo.HeaderOrigin, "http://localhost:5173")
		c := e.NewContext(req, httptest.NewRecorder())

		called := false
		handlerErr := mw.Protect(func(_ *echo.Context) error {
			called = true
			return nil
		})(c)
		if handlerErr != nil {
			t.Fatalf("unexpected error: %v", handlerErr)
		}
		if !called {
			t.Fatal("expected next handler to be called")
		}
	})

	t.Run("same-origin POST allowed", func(t *testing.T) {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/auth/refresh", nil)
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		c := e.NewContext(req, httptest.NewRecorder())

		called := false
		handlerErr := mw.Protect(func(_ *echo.Context) error {
			called = true
			return nil
		})(c)
		if handlerErr != nil {
			t.Fatalf("unexpected error: %v", handlerErr)
		}
		if !called {
			t.Fatal("expected next handler to be called")
		}
	})

	t.Run("GET allowed", func(t *testing.T) {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/auth/me", nil)
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		req.Header.Set(echo.HeaderOrigin, "https://evil.example")
		c := e.NewContext(req, httptest.NewRecorder())

		called := false
		handlerErr := mw.Protect(func(_ *echo.Context) error {
			called = true
			return nil
		})(c)
		if handlerErr != nil {
			t.Fatalf("unexpected error: %v", handlerErr)
		}
		if !called {
			t.Fatal("expected next handler to be called")
		}
	})
}

func TestRateLimit(t *testing.T) {
	limiter := RateLimit(2, time.Minute)
	e := echo.New()
	noop := func(_ *echo.Context) error { return nil }

	for i := range 2 {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/login", nil)
		req.RemoteAddr = "192.0.2.10:1234"
		c := e.NewContext(req, httptest.NewRecorder())

		if err := limiter(noop)(c); err != nil {
			t.Fatalf("request %d unexpectedly rejected: %v", i+1, err)
		}
	}

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/login", nil)
	req.RemoteAddr = "192.0.2.10:1234"
	c := e.NewContext(req, httptest.NewRecorder())

	assertAppError(t, limiter(noop)(c), apperr.KindTooManyRequests, "RATE_LIMIT_EXCEEDED")
}
