package domain

import (
	"time"
	"uuid"
)

type IdempotencyRecord struct {
	ID                  int64
	UserID              int64
	Key                 uuid.UUID
	RequestHash         string
	ResponseStatus      int
	ResponseChipherText []byte
	CreatedAt           time.Time
	ExpiresAt           time.Time
}

type CreateIdempotencyRecordParams struct {
	UserID              int64
	Key                 uuid.UUID
	RequestHash         string
	ResponseStatus      int
	ResponseChipherText []byte
	ExpiresAt           time.Time
}
