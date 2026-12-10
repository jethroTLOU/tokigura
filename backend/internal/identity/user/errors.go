package user

import "github.com/jethroTLOU/tokigura/internal/core/apperr"

var (
	ErrNotFound      = apperr.NotFound("USER_NOT_FOUND", "user not found")
	ErrAlreadyExists = apperr.Conflict("USER_ALREADY_EXISTS", "username or email already exists")
)
