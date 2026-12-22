package session

import (
	"net/netip"
	"time"
	"uuid"
)

type Session struct {
	ID            uuid.UUID
	UserID        uuid.UUID
	TokenHash     string `json:"-"`
	DeviceInfo    string
	IPAddress     netip.Addr
	LastIPAddress netip.Addr
	ExpiresAt     time.Time
	CreatedAt     time.Time
}
