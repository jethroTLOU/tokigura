package middleware

import (
	"slices"
	"strings"
	"uuid"

	"github.com/labstack/echo/v5"

	"github.com/jethroTLOU/tokigura/internal/core/apperr"
	"github.com/jethroTLOU/tokigura/internal/core/domain"
	"github.com/jethroTLOU/tokigura/internal/core/jwt"
	"github.com/jethroTLOU/tokigura/internal/core/logger"
)

const (
	ctxKeyUserID   = "auth_user_id"
	ctxKeyUserRole = "auth_user_role"
)

type tokenParser interface {
	Parse(tokenString string) (*jwt.TokenPayload, error)
}

type AuthMiddleware struct {
	tokens tokenParser
}

func NewAuthMiddleware(tokens tokenParser) *AuthMiddleware {
	return &AuthMiddleware{tokens: tokens}
}

func (m *AuthMiddleware) Required(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		authHeader := c.Request().Header.Get(echo.HeaderAuthorization)
		tokenString, ok := strings.CutPrefix(authHeader, "Bearer ")
		if !ok || tokenString == "" {
			return apperr.Unauthorized(
				"AUTH_MISSING_TOKEN",
				"missing or invalid authorization header",
			)
		}

		payload, err := m.tokens.Parse(tokenString)
		if err != nil {
			return apperr.Unauthorized("AUTH_INVALID_TOKEN", "invalid or expired token")
		}

		c.Set(ctxKeyUserID, payload.UserID)
		c.Set(ctxKeyUserRole, payload.Role)

		req := c.Request()
		c.SetRequest(req.WithContext(logger.WithUserID(req.Context(), payload.UserID.String())))

		return next(c)
	}
}

func (m *AuthMiddleware) RequireRole(allowedRoles ...domain.Role) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			role, ok := GetUserRole(c)
			if !ok {
				return apperr.Unauthorized("AUTH_UNAUTHORIZED", "unauthorized")
			}

			if !slices.Contains(allowedRoles, role) {
				return apperr.Forbidden("AUTH_INSUFFICIENT_PERMISSIONS", "insufficient permissions")
			}

			return next(c)
		}
	}
}

func GetUserID(c *echo.Context) (uuid.UUID, bool) {
	val, ok := c.Get(ctxKeyUserID).(uuid.UUID)
	return val, ok
}

func GetUserRole(c *echo.Context) (domain.Role, bool) {
	val, ok := c.Get(ctxKeyUserRole).(domain.Role)
	return val, ok
}
