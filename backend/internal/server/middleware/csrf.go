package middleware

import (
	"fmt"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/jethroTLOU/tokigura/internal/core/apperr"
)

type CSRFMiddleware struct {
	cop *http.CrossOriginProtection
}

func NewCSRFMiddleware(allowedOrigins []string) (*CSRFMiddleware, error) {
	cop := http.NewCrossOriginProtection()
	for _, origin := range allowedOrigins {
		if origin == "*" {
			continue
		}

		if err := cop.AddTrustedOrigin(origin); err != nil {
			return nil, fmt.Errorf("add trusted CSRF origin %q: %w", origin, err)
		}
	}

	return &CSRFMiddleware{cop: cop}, nil
}

func (m *CSRFMiddleware) Protect(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		if err := m.cop.Check(c.Request()); err != nil {
			return apperr.Forbidden("CSRF_REJECTED", "cross-origin request rejected")
		}

		return next(c)
	}
}
