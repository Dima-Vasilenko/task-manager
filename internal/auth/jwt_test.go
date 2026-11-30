package auth

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestValidGeneration(t *testing.T) {
	manager, err := NewJWTManager([]byte("secret-key"), "task-manager", time.Minute*15)
	if err != nil {
		t.Fatalf("recive error in creating JWTManager: %v", err)
	}

	token, errT := manager.GenerateAccessToken(10)
	if errT != nil {
		t.Fatalf("recive error in generation token: %v", errT)
	}

	id, err := manager.ValidateAccessToken(token)
	if err != nil {
		t.Fatalf("recive error in validating token: %v", errT)
	}

	if id != 10 {
		t.Errorf("recieve %v, expect: %v", id, 10)
	}
}

func TestInValidGeneration(t *testing.T) {
	manager, err := NewJWTManager([]byte("secret-key"), "task-manager", time.Minute*15)
	if err != nil {
		t.Fatalf("recive error in creating JWTManager: %v", err)
	}

	_, errT := manager.GenerateAccessToken(10)
	if errT != nil {
		t.Fatalf("recive error in generation token: %v", errT)
	}

	manager2, err := NewJWTManager([]byte("secret-key-2"), "task-manager", time.Minute*15)
	if err != nil {
		t.Fatalf("recive error in creating JWTManager: %v", err)
	}

	manager3, err := NewJWTManager([]byte("secret-key"), "task-manager-2", time.Minute*15)
	if err != nil {
		t.Fatalf("recive error in creating JWTManager: %v", err)
	}

	token, errT := manager2.GenerateAccessToken(10)
	if errT != nil {
		t.Fatalf("recive error in generation token: %v", errT)
	}

	_, err2 := manager.ValidateAccessToken(token)
	if !errors.Is(err2, ErrInvalidToken) {
		t.Fatalf("should claim an error case of different seckrets, but get: %v", err2)
	}

	token2, errT := manager3.GenerateAccessToken(10)
	if errT != nil {
		t.Fatalf("recive error in generation token: %v", errT)
	}

	_, err3 := manager.ValidateAccessToken(token2)
	if !errors.Is(err3, ErrInvalidToken) {
		t.Fatalf("should claim an error case of different issures: %v", err2)
	}
}

func TestModifiedPlayload(t *testing.T) {
	manager, err := NewJWTManager([]byte("secret-key"), "task-manager", time.Minute*15)
	if err != nil {
		t.Fatalf("recive error in creating JWTManager: %v", err)
	}

	token, errT := manager.GenerateAccessToken(10)
	if errT != nil {
		t.Fatalf("recive error in generation token: %v", errT)
	}

	parts := strings.Split(token, ".")
	parts[1] += "a"
	token = strings.Join(parts, ".")

	_, errV := manager.ValidateAccessToken(token)
	if !errors.Is(errV, ErrInvalidToken) {
		t.Fatalf("token must be broke after changing playload: %v", errV)
	}
}

func TestInvalidSubject(t *testing.T) {
	claims := Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   "abc",
			Issuer:    "task-manager",
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(15 * time.Minute)),
		},
	}

	tokenJWT := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	token, err := tokenJWT.SignedString([]byte("secret-key"))
	if err != nil {
		t.Fatalf("recive error in creating jwt token: %v", err)
	}

	manager, err := NewJWTManager([]byte("secret-key"), "task-manager", time.Minute*15)
	if err != nil {
		t.Fatalf("recive error in creating JWTManager: %v", err)
	}

	_, errV := manager.ValidateAccessToken(token)
	if !errors.Is(errV, ErrInvalidUserID) {
		t.Fatalf("token must be broke after changing playload: %v", errV)
	}
}
