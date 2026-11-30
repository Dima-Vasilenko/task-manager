package domain

import (
	"time"
	"uuid"
)

type RefreshToken struct {
	ID           int64
	UserID       int64
	SessionID    uuid.UUID
	TokenHash    string
	CreatedAt    time.Time
	ExpiresAt    time.Time
	RevokedAt    *time.Time
	ReplacedByID *int64
}

type CreateRefreshTokenParams struct {
	UserID    int64
	SessionID uuid.UUID
	TokenHash string
	ExpiresAt time.Time
}
