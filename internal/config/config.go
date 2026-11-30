package config

import (
	"fmt"
	"os"
	"time"
)

type Config struct {
	Port        string
	DatabaseURL string
	JWTSecret   string
	TTL         time.Duration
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

	ttl, err := time.ParseDuration(os.Getenv("REFRESH_TOKEN_TLL"))
	if err != nil {
		return Config{}, fmt.Errorf("dont found REFRESH_TOKEN_TLL environment")
	}

	return Config{
		Port:        port,
		DatabaseURL: dbUrl,
		JWTSecret:   jwtSecret,
		TTL:         ttl,
	}, nil
}
