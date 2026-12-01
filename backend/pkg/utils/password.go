package utils

import (
	"strings"

	"golang.org/x/crypto/bcrypt"
)

// bcryptCost is the bcrypt cost factor. Issue #17 requires cost=12.
const bcryptCost = 12

// MinPasswordLength is the minimum length accepted by ValidatePasswordStrength.
const MinPasswordLength = 10

// commonPasswords is a small deny-list of passwords that are heavily reused in
// credential-stuffing wordlists. Keys are lower-case.
var commonPasswords = map[string]struct{}{
	"12345678":      {},
	"123456789":     {},
	"1234567890":    {},
	"password":      {},
	"password1":     {},
	"password123":   {},
	"passw0rd":      {},
	"p@ssw0rd":      {},
	"p@ssw0rd123":   {},
	"qwerty123":     {},
	"qwertyuiop":    {},
	"abc12345":      {},
	"abcd1234":      {},
	"a12345678":     {},
	"admin123":      {},
	"admin123456":   {},
	"administrator": {},
	"letmein123":    {},
	"welcome123":    {},
	"welcome123!":   {},
	"iloveyou123":   {},
	"starbyte123":   {},
	"test123456":    {},
	"changeme123":   {},
	"1qaz2wsx3edc":  {},
	"zaq12wsxcde3":  {},
}

// HashPassword returns a bcrypt hash of the given plain-text password.
func HashPassword(password string) (string, error) {
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	if err != nil {
		return "", err
	}
	return string(bytes), nil
}

// CheckPassword reports whether the plain-text password matches the bcrypt hash.
func CheckPassword(password, hash string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	return err == nil
}

// ValidatePasswordStrength checks that a password meets the minimum strength
// requirements: at least MinPasswordLength characters, containing upper-case
// letters, lower-case letters, digits and at least one symbol, and not being a
// well-known weak password.
func ValidatePasswordStrength(password string) bool {
	if len([]rune(password)) < MinPasswordLength {
		return false
	}
	var hasUpper, hasLower, hasDigit, hasSymbol bool
	for _, ch := range password {
		switch {
		case ch >= 'A' && ch <= 'Z':
			hasUpper = true
		case ch >= 'a' && ch <= 'z':
			hasLower = true
		case ch >= '0' && ch <= '9':
			hasDigit = true
		default:
			hasSymbol = true
		}
	}
	if !hasUpper || !hasLower || !hasDigit || !hasSymbol {
		return false
	}
	if _, weak := commonPasswords[strings.ToLower(password)]; weak {
		return false
	}
	return true
}
