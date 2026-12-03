package config

import (
	"fmt"
	"os"
	"time"
)

type Config struct {
	Port           string
	DatabaseURL    string
	JWTSecret      string
	TTL            time.Duration
	EncryptionKey  string
	IdempotencyTTL time.Duration
}

func Load() (Config, error) {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	dbUrl := os.Getenv("DATABASE_URL")
	if dbUrl == "" {
		return Config{}, fmt.Errorf("dont found DATABASE_URL environment")
	}

	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		return Config{}, fmt.Errorf("dont found JWT_SECRET environment")
	}

	ttl, err := time.ParseDuration(os.Getenv("REFRESH_TOKEN_TTL"))
	if err != nil {
		return Config{}, fmt.Errorf("dont found REFRESH_TOKEN_TTL environment")
	}
	if ttl <= 0 {
		return Config{}, fmt.Errorf("value of ttl must be positive")
	}

	key := os.Getenv("ENCRYPT_KEY")
	if key == "" {
		return Config{}, fmt.Errorf("dont found ENCRYPT_KEY environment")
	}

	iTTL, err := time.ParseDuration(os.Getenv("IDEMPOTENCY_KEY_TTL"))
	if err != nil {
		return Config{}, fmt.Errorf("dont found IDEMPOTENCY_KEY_TTL environment")
	}
	if iTTL <= 0 {
		return Config{}, fmt.Errorf("value of iTTL must be positive")
	}

	return Config{
		Port:           port,
		DatabaseURL:    dbUrl,
		JWTSecret:      jwtSecret,
		TTL:            ttl,
		EncryptionKey:  key,
		IdempotencyTTL: iTTL,
	}, nil
}
