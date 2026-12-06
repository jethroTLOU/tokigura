package user

import "github.com/jethroTLOU/tokigura/internal/core/apperr"

var (
	ErrNotFound      = apperr.NotFound("user not found")
	ErrAlreadyExists = apperr.Conflict("username or email already exists")
)
