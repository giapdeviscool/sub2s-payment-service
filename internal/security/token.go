package security

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"sub2s-payment-service/internal/identity"
)

type Claims struct {
	UserID   string        `json:"userId"`
	Username string        `json:"username"`
	Role     identity.Role `json:"role"`
	jwt.RegisteredClaims
}

type Tokens struct{ keys KeyPair }

func NewTokens(keys KeyPair) *Tokens { return &Tokens{keys: keys} }

func (t *Tokens) Sign(user identity.User) (string, error) {
	if t.keys.Private == nil {
		return "", errors.New("RSA signing key is not configured")
	}
	if !user.Valid() || !ValidUUID(user.ID) {
		return "", errors.New("invalid session identity")
	}
	now := time.Now()
	claims := Claims{UserID: user.ID, Username: user.Username, Role: user.Role,
		RegisteredClaims: jwt.RegisteredClaims{IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(24 * time.Hour))}}
	return jwt.NewWithClaims(jwt.SigningMethodRS256, claims).SignedString(t.keys.Private)
}

func (t *Tokens) Verify(token string) (identity.User, error) {
	var claims Claims
	parsed, err := jwt.ParseWithClaims(token, &claims, func(*jwt.Token) (any, error) { return t.keys.Public, nil },
		jwt.WithValidMethods([]string{"RS256"}), jwt.WithExpirationRequired(), jwt.WithIssuedAt())
	user := identity.User{ID: claims.UserID, Username: claims.Username, Role: claims.Role}
	if err != nil || parsed == nil || !parsed.Valid || !user.Valid() || !ValidUUID(user.ID) {
		return identity.User{}, errors.New("invalid or expired session token")
	}
	return user, nil
}
