package session

import (
	"net/netip"
	"time"
	"uuid"
)

type CreateParams struct {
	UserID    uuid.UUID
	IP        netip.Addr
	UserAgent string
}

type RotateParams struct {
	SessionID uuid.UUID
	OldHash   string
	IP        netip.Addr
}

type updateRotatedParams struct {
	ID        uuid.UUID
	OldHash   string
	NewHash   string
	IP        netip.Addr
	ExpiresAt time.Time
}

type IssuedToken struct {
	Token     string
	ExpiresAt time.Time
}
