package token

import (
	"crypto/rand"
	"encoding/hex"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type Claims struct {
	UserID    string `json:"uid"`
	OrgID     string `json:"org"`
	Role      string `json:"role"`
	MachineID string `json:"mid,omitempty"`
	jwt.RegisteredClaims
}

// NewRandom generates a cryptographically random hex string of n bytes.
func NewRandom(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// Issue signs a new JWT and returns (signedToken, jtiRaw, error).
func Issue(secret []byte, userID, orgID, username, role, machineID string, ttl time.Duration) (string, string, error) {
	now := time.Now()
	jti, err := NewRandom(16)
	if err != nil {
		return "", "", err
	}

	claims := Claims{
		UserID:    userID,
		OrgID:     orgID,
		Role:      role,
		MachineID: machineID,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   username,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
			ID:        jti,
		},
	}

	t := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := t.SignedString(secret)
	if err != nil {
		return "", "", err
	}
	return signed, jti, nil
}

// Parse validates and parses a JWT, returning its claims.
func Parse(secret []byte, tokenStr string) (*Claims, error) {
	t, err := jwt.ParseWithClaims(tokenStr, &Claims{}, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, jwt.ErrSignatureInvalid
		}
		return secret, nil
	})
	if err != nil {
		return nil, err
	}
	claims, ok := t.Claims.(*Claims)
	if !ok || !t.Valid {
		return nil, jwt.ErrTokenInvalidClaims
	}
	return claims, nil
}
