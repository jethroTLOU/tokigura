package user

import (
	"time"
	"uuid"

	"github.com/jethroTLOU/tokigura/internal/core/domain"
)

type User struct {
	ID        uuid.UUID
	Email     string
	Username  string
	Role      domain.Role
	Password  string `json:"-"`
	Avatar    *string
	CreatedAt time.Time
	UpdatedAt time.Time
}
