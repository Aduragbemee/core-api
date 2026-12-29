package validation

import (
	"fmt"
	"net/mail"
	"net/url"
	"strings"
	"unicode"
)

func IsValidEmail(email string) bool {
	email = strings.TrimSpace(email)
	if len(email) < 5 || len(email) > 254 {
		return false
	}
	addr, err := mail.ParseAddress(email)
	if err != nil {
		return false
	}
	return strings.EqualFold(addr.Address, email)
}

// IsSafeURL ensures non-empty URLs use http or https schemes only (blocks javascript:, data:, etc.).
func IsSafeURL(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return true
	}
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// ValidatePassword enforces strong password policy (min 10 chars, upper, lower, digit).
func ValidatePassword(pw string) error {
	if len(pw) < 10 || len(pw) > 128 {
		return fmt.Errorf("password must be between 10 and 128 characters")
	}
	var hasUpper, hasLower, hasDigit bool
	for _, r := range pw {
		switch {
		case unicode.IsUpper(r):
			hasUpper = true
		case unicode.IsLower(r):
			hasLower = true
		case unicode.IsDigit(r):
			hasDigit = true
		}
	}
	if !hasUpper || !hasLower || !hasDigit {
		return fmt.Errorf("password must include uppercase, lowercase, and numeric characters")
	}
	return nil
}

func IsOneOf(val string, allowed ...string) bool {
	for _, a := range allowed {
		if val == a {
			return true
		}
	}
	return false
}
