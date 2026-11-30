package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
)

type GeneratedRefreshToken struct {
	PlainToken string
	TokenHash  string
}

type RefreshTokenGenerator interface {
	GenerateRefreshToken() (GeneratedRefreshToken, error)
	Hash(token string) string
}

type RefreshTokenManager struct {
}

func NewRefreshTokenManager() *RefreshTokenManager {
	return &RefreshTokenManager{}
}

func (m *RefreshTokenManager) GenerateRefreshToken() (GeneratedRefreshToken, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return GeneratedRefreshToken{}, fmt.Errorf(
			"error in generating random data: %w", err,
		)
	}

	//преобразование в url-safe алфавит для передачи пользователю
	plainToken := base64.RawURLEncoding.EncodeToString(buf)
	hash := sha256.Sum256([]byte(plainToken))
	hashToken := hex.EncodeToString(hash[:])
	return GeneratedRefreshToken{
		PlainToken: plainToken,
		TokenHash:  hashToken,
	}, nil
}

func (m *RefreshTokenManager) Hash(token string) string {
	hash := sha256.Sum256([]byte(token))
	hashToken := hex.EncodeToString(hash[:])
	return hashToken
}
