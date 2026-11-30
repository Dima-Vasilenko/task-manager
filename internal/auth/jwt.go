package auth

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

var (
	ErrInvalidJWTManagerParams = errors.New("invalid params to create JWTManager")
	ErrInvalidUserID           = errors.New("invalid user ID")
	ErrInvalidTokenMethod      = errors.New("invalid token method")
	ErrInvalidToken            = errors.New("invalid token")
)

type TokenManager interface {
	GenerateAccessToken(userID int64) (string, error)
	ValidateAccessToken(tokenString string) (int64, error)
	GetTTL() time.Duration
}

type JWTManager struct {
	secretKey []byte
	issuer    string
	tokenTTL  time.Duration
}

type Claims struct {
	jwt.RegisteredClaims
}

func NewJWTManager(key []byte, issuer string, tokenTTL time.Duration) (*JWTManager, error) {
	if len(key) == 0 || strings.TrimSpace(issuer) == "" || tokenTTL <= 0 {
		return nil, ErrInvalidJWTManagerParams
	}

	return &JWTManager{
		secretKey: append([]byte(nil), key...),
		issuer:    issuer,
		tokenTTL:  tokenTTL,
	}, nil
}

func (m *JWTManager) GenerateAccessToken(userID int64) (string, error) {
	if userID <= 0 {
		return "", ErrInvalidUserID
	}

	now := time.Now()

	claims := Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   strconv.FormatInt(userID, 10),
			Issuer:    m.issuer,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(m.tokenTTL)),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenStr, err := token.SignedString(m.secretKey)
	if err != nil {
		return "", err
	}
	return tokenStr, nil
}

func (m *JWTManager) ValidateAccessToken(tokenString string) (int64, error) {
	claims := Claims{}

	jwToken, err := jwt.ParseWithClaims(tokenString, &claims,
		func(token *jwt.Token) (interface{}, error) {
			if token.Method != jwt.SigningMethodHS256 {
				return nil, ErrInvalidTokenMethod
			}
			return m.secretKey, nil
		},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(m.issuer),
		jwt.WithExpirationRequired(),
	)
	if err != nil || !jwToken.Valid {
		return 0, ErrInvalidToken
	}

	id, err := strconv.ParseInt(claims.Subject, 10, 64)
	if err != nil || id <= 0 {
		return 0, ErrInvalidUserID
	}
	return id, nil
}

func (m *JWTManager) GetTTL() time.Duration {
	return m.tokenTTL
}
