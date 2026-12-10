package auth

import "github.com/jethroTLOU/tokigura/internal/core/apperr"

var (
	ErrInvalidCredentials  = apperr.Unauthorized("AUTH_INVALID_CREDENTIALS", "invalid username or password")
	ErrMissingRefreshToken = apperr.Unauthorized("AUTH_MISSING_REFRESH_TOKEN", "missing refresh token")
	ErrInvalidSession      = apperr.Unauthorized("AUTH_INVALID_SESSION", "invalid session")
	ErrSessionExpired      = apperr.Unauthorized("AUTH_SESSION_EXPIRED", "session expired")
	ErrUserNotFound        = apperr.Unauthorized("AUTH_USER_NOT_FOUND", "user not found")
)
