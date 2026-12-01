package security

import (
	"errors"
	"golang.org/x/crypto/bcrypt"
)

func HashPassword(password string) (string, error) {
	if len(password) == 0 || len(password) > 72 {
		return "", errors.New("password must contain between 1 and 72 bytes")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), 10)
	return string(hash), err
}

// VerifyPassword accepts the existing Node bcrypt hashes, including its 72-byte
// truncation convention. New passwords are bounded by HashPassword instead.
func VerifyPassword(hash, password string) bool {
	input := []byte(password)
	if len(input) > 72 {
		input = input[:72]
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), input) == nil
}
