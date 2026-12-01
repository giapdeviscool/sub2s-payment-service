package security

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
)

type Credentials struct{ ClientID, SecretKey, WebhookSecret string }

func randomCredential(prefix string) string {
	var value [16]byte
	rand.Read(value[:])
	return prefix + "_" + hex.EncodeToString(value[:])
}

func NewCredentials() Credentials {
	return Credentials{ClientID: randomCredential("client"), SecretKey: NewSecretKey(), WebhookSecret: randomCredential("whsec")}
}

func NewSecretKey() string { return randomCredential("sec") }

func NewUUID() string {
	var value [16]byte
	rand.Read(value[:])
	value[6] = (value[6] & 0x0f) | 0x40
	value[8] = (value[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", value[:4], value[4:6], value[6:8], value[8:10], value[10:])
}

func ValidUUID(value string) bool {
	if len(value) != 36 || value[8] != '-' || value[13] != '-' || value[18] != '-' || value[23] != '-' {
		return false
	}
	decoded, err := hex.DecodeString(strings.ReplaceAll(value, "-", ""))
	return err == nil && len(decoded) == 16
}
