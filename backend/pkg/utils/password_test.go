package utils

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestValidatePasswordStrength_Valid(t *testing.T) {
	valid := []string{
		"NewPass456!",
		"Str0ng#Pass",
		"C0mpl3x!ty9",
		"Abc12345!x",
	}
	for _, pwd := range valid {
		assert.True(t, ValidatePasswordStrength(pwd), "password should be valid: %s", pwd)
	}
}

func TestValidatePasswordStrength_TooShort(t *testing.T) {
	short := []string{"", "a", "ab1", "1234567", "Abc12345", "Abc1234!"}
	for _, pwd := range short {
		assert.False(t, ValidatePasswordStrength(pwd), "password should be rejected (too short): %s", pwd)
	}
}

func TestValidatePasswordStrength_MissingCharacterClass(t *testing.T) {
	cases := map[string]string{
		"alllowercase1!": "缺少大写字母",
		"ALLUPPER123!":   "缺少小写字母",
		"NoDigits!abc":   "缺少数字",
		"NoSpecial123A":  "缺少特殊字符",
	}
	for pwd, reason := range cases {
		assert.False(t, ValidatePasswordStrength(pwd), "password should be rejected (%s): %s", reason, pwd)
	}
}

func TestValidatePasswordStrength_CommonPassword(t *testing.T) {
	assert.False(t, ValidatePasswordStrength("Password123"))
	assert.False(t, ValidatePasswordStrength("Welcome123!"))
	assert.False(t, ValidatePasswordStrength("Admin123456"))
}

func TestHashPassword_AndCheckPassword(t *testing.T) {
	password := "NewPass456!"
	hash, err := HashPassword(password)
	assert.NoError(t, err)
	assert.NotEmpty(t, hash)
	assert.NotEqual(t, password, hash)

	// Correct password
	assert.True(t, CheckPassword(password, hash))
	// Wrong password
	assert.False(t, CheckPassword("wrongpass", hash))
}

func TestHashPassword_DifferentHashes(t *testing.T) {
	password := "SamePassword123!"
	hash1, _ := HashPassword(password)
	hash2, _ := HashPassword(password)
	// bcrypt generates different hashes due to random salt
	assert.NotEqual(t, hash1, hash2)
}
