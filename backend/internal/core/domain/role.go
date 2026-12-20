package domain

import (
	"database/sql/driver"
	"fmt"
)

//nolint:recvcheck // sql.Scanner requires a pointer receiver while value methods operate on Role values.
type Role string

const (
	RoleUser  Role = "user"
	RoleAdmin Role = "admin"
)

func (r Role) IsValid() bool {
	switch r {
	case RoleUser, RoleAdmin:
		return true
	default:
		return false
	}
}

func (r Role) String() string {
	return string(r)
}

func (r Role) Value() (driver.Value, error) {
	if !r.IsValid() {
		return nil, fmt.Errorf("invalid role %q", string(r))
	}

	return string(r), nil
}

func (r *Role) Scan(src any) error {
	var raw string
	switch v := src.(type) {
	case string:
		raw = v
	case []byte:
		raw = string(v)
	default:
		return fmt.Errorf("scan role: unsupported source type %T", src)
	}

	role := Role(raw)
	if !role.IsValid() {
		return fmt.Errorf("scan role: invalid role %q", raw)
	}

	*r = role
	return nil
}
