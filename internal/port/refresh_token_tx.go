package port

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"uuid"

	"github.com/Dima-Vasilenko/task-manager/internal/domain"
)

type RefreshTokenTx interface {
	GetByHashForUpdate(ctx context.Context, hash string) (domain.RefreshToken, error)
	Create(ctx context.Context, token domain.CreateRefreshTokenParams) (domain.RefreshToken, error)
	Revoke(ctx context.Context, id, replacedByID int64) error
	RevokeSession(ctx context.Context, sessionID uuid.UUID) error
	RevokeAllByUserID(ctx context.Context, userID int64) error

	Commit() error
	Rollback() error
}

var (
	ErrIncorrectRowsAffected = errors.New("incorrect amount of rows affected")
	ErrRefreshTokenNotFound  = errors.New("refresh token not found")
)

type refreshTokenTx struct {
	tx *sql.Tx
}

func NewRefreshTokenTx(tx *sql.Tx) *refreshTokenTx {
	return &refreshTokenTx{
		tx: tx,
	}
}

func (r *refreshTokenTx) GetByHashForUpdate(ctx context.Context, hash string) (domain.RefreshToken, error) {
	var token domain.RefreshToken
	query := `SELECT id, user_id, session_id, refresh_hash, created_at, expires_at, revoked_at, replaced_by_id
				FROM app.refresh_tokens
				WHERE refresh_hash = $1
				FOR UPDATE
	`
	err := r.tx.QueryRowContext(ctx, query, hash).Scan(&token.ID, &token.UserID, &token.SessionID, &token.TokenHash, &token.CreatedAt, &token.ExpiresAt, &token.RevokedAt, &token.ReplacedByID)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.RefreshToken{}, ErrRefreshTokenNotFound
	}

	if err != nil {
		return domain.RefreshToken{}, fmt.Errorf("get token by hash for update: %w", err)
	}
	return token, nil
}

func (r *refreshTokenTx) Create(ctx context.Context, token domain.CreateRefreshTokenParams) (domain.RefreshToken, error) {
	var result domain.RefreshToken
	query := "INSERT INTO app.refresh_tokens (refresh_hash, session_id, user_id, expires_at) VALUES ($1, $2, $3, $4) RETURNING id, user_id, session_id, refresh_hash, created_at, expires_at, revoked_at, replaced_by_id"
	err := r.tx.QueryRowContext(ctx, query, token.TokenHash, token.SessionID, token.UserID, token.ExpiresAt).Scan(
		&result.ID, &result.UserID, &result.SessionID, &result.TokenHash, &result.CreatedAt, &result.ExpiresAt, &result.RevokedAt, &result.ReplacedByID,
	)
	if err != nil {
		return domain.RefreshToken{}, fmt.Errorf("create refresh token: %w", err)
	}

	return result, nil
}

func (r *refreshTokenTx) Revoke(ctx context.Context, id, replacedByID int64) error {
	query := `UPDATE app.refresh_tokens 
			  SET revoked_at = now(), replaced_by_id = $1 
			  WHERE revoked_at IS NULL 
			  	AND id = $2
	`
	res, err := r.tx.ExecContext(ctx, query, replacedByID, id)
	if err != nil {
		return fmt.Errorf("revoke token: %w", err)
	}
	amount, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("revoke token: %w", err)
	}
	if amount != 1 {
		return ErrIncorrectRowsAffected
	}

	return nil
}

func (r *refreshTokenTx) RevokeSession(ctx context.Context, sessionID uuid.UUID) error {
	query := `UPDATE app.refresh_tokens 
			  SET revoked_at = now()
			  WHERE revoked_at IS NULL 
			  	AND session_id = $1
	`
	res, err := r.tx.ExecContext(ctx, query, sessionID)
	if err != nil {
		return fmt.Errorf("revoke token: %w", err)
	}
	amount, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("revoke token: %w", err)
	}
	if amount < 0 {
		return ErrIncorrectRowsAffected
	}

	return nil
}

func (r *refreshTokenTx) RevokeAllByUserID(ctx context.Context, userID int64) error {
	query := `UPDATE app.refresh_tokens SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL`
	_, err := r.tx.ExecContext(ctx, query, userID)
	if err != nil {
		return fmt.Errorf("revoking at bd all user sessions: %w", err)
	}
	return nil
}

func (r *refreshTokenTx) Commit() error {
	if err := r.tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

func (r *refreshTokenTx) Rollback() error {
	if err := r.tx.Rollback(); err != nil {
		return fmt.Errorf("rollback: %w", err)
	}
	return nil
}
