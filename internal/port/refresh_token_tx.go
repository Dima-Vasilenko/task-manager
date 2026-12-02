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
	LockUser(ctx context.Context, userID int64) error
	GetByHashForUpdate(ctx context.Context, hash string) (domain.RefreshToken, error)
	Create(ctx context.Context, token domain.CreateRefreshTokenParams) (domain.RefreshToken, error)
	Revoke(ctx context.Context, id, replacedByID int64) error
	RevokeSession(ctx context.Context, sessionID uuid.UUID, userID int64) error
	RevokeAllByUserID(ctx context.Context, userID int64) error
	IsSessionRevoked(ctx context.Context, session_id uuid.UUID, userID int64) (bool, error)

	GetIdempotencyRecord(ctx context.Context, key uuid.UUID, userID int64) (domain.IdempotencyRecord, error)
	CreateIdempotencyRecord(ctx context.Context, params domain.CreateIdempotencyRecordParams) (domain.IdempotencyRecord, error)
	DeleteIdempotencyRecord(ctx context.Context, id, userID int64) error

	Commit() error
	Rollback() error
}

var (
	ErrIncorrectRowsAffected      = errors.New("incorrect amount of rows affected")
	ErrRefreshTokenNotFound       = errors.New("refresh token not found")
	ErrIdempotancyRecordDNotFound = errors.New("idempotancy record not found")
)

type refreshTokenTx struct {
	tx *sql.Tx
}

func NewRefreshTokenTx(tx *sql.Tx) *refreshTokenTx {
	return &refreshTokenTx{
		tx: tx,
	}
}

func (r *refreshTokenTx) LockUser(ctx context.Context, userID int64) error {
	query := `SELECT id FROM app.users WHERE id = $1 FOR UPDATE`
	var id int64
	err := r.tx.QueryRowContext(ctx, query, userID).Scan(&id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrIncorrectRowsAffected
		}
		return err
	}
	return nil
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
			  WHERE id = $2
			   AND revoked_at IS NULL 
			   AND replaced_by_id IS NULL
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

func (r *refreshTokenTx) RevokeSession(ctx context.Context, sessionID uuid.UUID, userID int64) error {
	query := `UPDATE app.refresh_tokens 
			  SET revoked_at = now()
			  WHERE revoked_at IS NULL 
			  	AND session_id = $1 
				AND user_id = $2
	`
	_, err := r.tx.ExecContext(ctx, query, sessionID, userID)
	if err != nil {
		return fmt.Errorf("revoke token: %w", err)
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

func (r *refreshTokenTx) GetIdempotencyRecord(ctx context.Context, key uuid.UUID, userID int64) (domain.IdempotencyRecord, error) {
	var record domain.IdempotencyRecord
	query := `SELECT id, user_id, idempotency_key, request_hash, response_chiphertext, response_status, created_at, expires_at 
					FROM app.idempotency_keys
						WHERE idempotency_key = $1
							AND user_id = $2`
	err := r.tx.QueryRowContext(ctx, query, key, userID).Scan(
		&record.ID, &record.UserID, &record.Key, &record.RequestHash, &record.ResponseChipherText, &record.ResponseStatus, &record.CreatedAt, &record.ExpiresAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.IdempotencyRecord{}, ErrIdempotancyRecordDNotFound
		}
		return domain.IdempotencyRecord{}, fmt.Errorf("getting record from db: %w", err)
	}
	return record, nil
}

func (r *refreshTokenTx) CreateIdempotencyRecord(ctx context.Context, params domain.CreateIdempotencyRecordParams) (domain.IdempotencyRecord, error) {
	var record domain.IdempotencyRecord
	query := `INSERT INTO app.idempotency_keys (user_id, idempotency_key, request_hash, response_chiphertext, response_status, expires_at)
				VALUES ($1, $2, $3, $4, $5, $6) 
					RETURNING id, user_id, idempotency_key, request_hash, response_chiphertext, response_status, created_at, expires_at`
	err := r.tx.QueryRowContext(ctx, query, params.UserID, params.Key, params.RequestHash, params.ResponseChipherText, params.ResponseStatus, params.ExpiresAt).Scan(
		&record.ID, &record.UserID, &record.Key, &record.RequestHash, &record.ResponseChipherText, &record.ResponseStatus, &record.CreatedAt, &record.ExpiresAt,
	)
	if err != nil {
		return domain.IdempotencyRecord{}, fmt.Errorf("creating record in db: %w", err)
	}
	return record, nil
}

func (r *refreshTokenTx) DeleteIdempotencyRecord(ctx context.Context, id, userID int64) error {
	query := `DELETE FROM app.idempotency_keys WHERE id = $1 AND user_id = $2`
	res, err := r.tx.ExecContext(ctx, query, id, userID)
	if err != nil {
		return fmt.Errorf("deliting idempotency record: %w", err)
	}
	amount, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("amount getting: %w", err)
	}
	if amount == 0 {
		return ErrIncorrectRowsAffected
	}
	return nil
}

func (r *refreshTokenTx) IsSessionRevoked(ctx context.Context, sessionID uuid.UUID, userID int64) (bool, error) {
	var amount int
	query := `SELECT COUNT(*) FROM app.refresh_tokens WHERE session_id = $1 AND user_id = $2 AND revoked_at IS NULL`
	err := r.tx.QueryRowContext(ctx, query, sessionID, userID).Scan(&amount)
	if err != nil {
		return true, fmt.Errorf("is session revoked: %w", err)
	}
	return amount == 0, nil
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
