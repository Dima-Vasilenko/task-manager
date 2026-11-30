package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Dima-Vasilenko/task-manager/internal/domain"
	"github.com/Dima-Vasilenko/task-manager/internal/port"
)

var (
	ErrRefreshTokenNotFound = errors.New("refresh token not found")
)

type RefreshTokenRepository struct {
	db *sql.DB
}

func NewRefreshTokenRepository(db *sql.DB) *RefreshTokenRepository {
	return &RefreshTokenRepository{
		db: db,
	}
}

func (r *RefreshTokenRepository) Create(ctx context.Context, token domain.CreateRefreshTokenParams) (domain.RefreshToken, error) {
	var result domain.RefreshToken
	query := "INSERT INTO app.refresh_tokens (refresh_hash, session_id, user_id, expires_at) VALUES ($1, $2, $3, $4) RETURNING id, user_id, session_id, refresh_hash, created_at, expires_at, revoked_at, replaced_by_id"
	err := r.db.QueryRowContext(ctx, query, token.TokenHash, token.SessionID, token.UserID, token.ExpiresAt).Scan(
		&result.ID, &result.UserID, &result.SessionID, &result.TokenHash, &result.CreatedAt, &result.ExpiresAt, &result.RevokedAt, &result.ReplacedByID,
	)
	if err != nil {
		return domain.RefreshToken{}, fmt.Errorf("create refresh token: %w", err)
	}

	return result, nil
}

func (r *RefreshTokenRepository) GetByHash(ctx context.Context, hash string) (domain.RefreshToken, error) {
	var result domain.RefreshToken
	query := "SELECT id, user_id, session_id, refresh_hash, created_at, expires_at, revoked_at, replaced_by_id FROM app.refresh_tokens WHERE refresh_hash = $1"
	err := r.db.QueryRowContext(ctx, query, hash).Scan(
		&result.ID, &result.UserID, &result.SessionID, &result.TokenHash, &result.CreatedAt, &result.ExpiresAt, &result.RevokedAt, &result.ReplacedByID,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.RefreshToken{}, ErrRefreshTokenNotFound
	}

	if err != nil {
		return domain.RefreshToken{}, fmt.Errorf("get refresh token by hash: %w", err)
	}

	return result, nil
}

func (r *RefreshTokenRepository) BeginTx(ctx context.Context) (port.RefreshTokenTx, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin transaction: %w", err)
	}
	tokenTx := port.NewRefreshTokenTx(tx)
	return tokenTx, nil
}
