package auth

import (
	"net/mail"
	"strings"
	"unicode/utf8"

	"github.com/jethroTLOU/tokigura/internal/core/apperr"
)

const (
	minUsernameLen = 3
	maxUsernameLen = 32
	minPasswordLen = 8
	maxPasswordLen = 72 // bcrypt hard input limit in bytes
	maxEmailLen    = 254
)

func (r *RegisterRequest) Validate() error {
	r.Normalize()

	errs := make(map[string]any)

	if r.Email == "" {
		errs["email"] = "email is required"
	} else if !isValidEmail(r.Email) {
		errs["email"] = "invalid email format"
	}

	if msg := validateRegisterUsername(r.Username); msg != "" {
		errs["username"] = msg
	}

	if msg := validateRegisterPassword(r.Password); msg != "" {
		errs["password"] = msg
	}

	if len(errs) > 0 {
		return apperr.Validation("VALIDATION_FAILED", "validation failed", errs)
	}
	return nil
}

func (r *LoginRequest) Validate() error {
	r.Normalize()

	errs := make(map[string]any)

	if r.Username == "" {
		errs["username"] = "username is required"
	} else if len(r.Username) > maxUsernameLen {
		errs["username"] = "username is too long"
	}

	if r.Password == "" {
		errs["password"] = "password is required"
	} else if len(r.Password) > maxPasswordLen {
		errs["password"] = "password must not exceed 72 bytes"
	}

	if len(errs) > 0 {
		return apperr.Validation("VALIDATION_FAILED", "validation failed", errs)
	}

	return nil
}

func validateRegisterUsername(username string) string {
	if username == "" {
		return "username is required"
	}

	if len(username) < minUsernameLen || len(username) > maxUsernameLen {
		return "username must be between 3 and 32 characters"
	}

	for i := range len(username) {
		ch := username[i]
		isLower := ch >= 'a' && ch <= 'z'
		isDigit := ch >= '0' && ch <= '9'
		isAllowedPunct := ch == '_' || ch == '-' || ch == '.'
		if !isLower && !isDigit && !isAllowedPunct {
			return "username may only contain letters, numbers, '_', '-', and '.'"
		}
	}

	return ""
}

func validateRegisterPassword(password string) string {
	if password == "" {
		return "password is required"
	}

	if utf8.RuneCountInString(password) < minPasswordLen {
		return "password must be at least 8 characters"
	}

	if len(password) > maxPasswordLen {
		return "password must not exceed 72 bytes"
	}

	return ""
}

func isValidEmail(email string) bool {
	if len(email) > maxEmailLen {
		return false
	}

	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email {
		return false
	}

	_, domain, ok := strings.Cut(email, "@")
	return ok && strings.Contains(domain, ".") &&
		!strings.HasPrefix(domain, ".") &&
		!strings.HasSuffix(domain, ".")
}
