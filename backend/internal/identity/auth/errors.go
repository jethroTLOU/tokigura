package auth

import "github.com/jethroTLOU/tokigura/internal/core/apperr"

var (
	ErrInvalidCredentials = apperr.Unauthorized("invalid username or password")
	ErrInvalidSession     = apperr.Unauthorized("invalid session")
	ErrSessionExpired     = apperr.Unauthorized("session expired")
	ErrUserNotFound       = apperr.Unauthorized("user not found")
)
