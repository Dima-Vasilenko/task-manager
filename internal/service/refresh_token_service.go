package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"uuid"

	"github.com/Dima-Vasilenko/task-manager/internal/auth"
	"github.com/Dima-Vasilenko/task-manager/internal/domain"
	"github.com/Dima-Vasilenko/task-manager/internal/port"
	"github.com/Dima-Vasilenko/task-manager/internal/repository"
	"github.com/Dima-Vasilenko/task-manager/internal/security"
)

var (
	ErrInvalidUserID         = errors.New("invalid user id")
	ErrInvalidToken          = errors.New("invalid token")
	ErrSessionRevoked        = errors.New("session revoked")
	ErrIncorrectCreateParams = errors.New("incorrect params to create service")
	ErrInvalidIdempotencyKey = errors.New("invalid idempotency key")
	ErrRequestConflict       = errors.New("request conflict")
	ErrIdempotencyExpires    = errors.New("idempotency record has been expired")
)

type TokenRepository interface {
	Create(ctx context.Context, token domain.CreateRefreshTokenParams) (domain.RefreshToken, error)
	GetByHash(ctx context.Context, hash string) (domain.RefreshToken, error)
	BeginTx(context.Context) (port.RefreshTokenTx, error)
}

type IssuedRefreshToken struct {
	Token     string
	ExpiresAt time.Time
}

type TokenPair struct {
	AccessToken           string
	AccessTokenExpiresAt  time.Time
	RefreshToken          string
	RefreshTokenExpiresAt time.Time
}

type RefreshTokenService interface {
	Issue(ctx context.Context, userID int64) (IssuedRefreshToken, error)
	Rotate(ctx context.Context, plainToken string, key uuid.UUID) (TokenPair, error)
	Logout(ctx context.Context, plainToken string) error
	LogoutAll(ctx context.Context, userID int64) error
}

type refreshTokenService struct {
	repository     TokenRepository
	generator      auth.RefreshTokenGenerator
	tokenManger    auth.TokenManager
	ttl            time.Duration
	encryptor      security.ResponseEncryptor
	idempotencyTTL time.Duration
}

func NewRefreshTokenService(
	repo TokenRepository,
	generator auth.RefreshTokenGenerator,
	manager auth.TokenManager,
	duration time.Duration,
	encrypt security.ResponseEncryptor,
	idempTTL time.Duration) (*refreshTokenService, error) {

	if duration <= 0 || idempTTL <= 0 {
		return nil, ErrIncorrectCreateParams
	}

	if repo == nil || generator == nil || manager == nil || encrypt == nil {
		return nil, ErrIncorrectCreateParams
	}

	return &refreshTokenService{
		repository:     repo,
		generator:      generator,
		tokenManger:    manager,
		ttl:            duration,
		encryptor:      encrypt,
		idempotencyTTL: idempTTL,
	}, nil
}

func (s *refreshTokenService) Issue(ctx context.Context, userID int64) (IssuedRefreshToken, error) {
	if userID <= 0 {
		return IssuedRefreshToken{}, ErrInvalidUserID
	}

	tokenTx, err := s.repository.BeginTx(ctx)
	if err != nil {
		return IssuedRefreshToken{}, fmt.Errorf("begin tx: %w", err)
	}

	defer func() {
		_ = tokenTx.Rollback()
	}()

	errLock := tokenTx.LockUser(ctx, userID)
	if errLock != nil {

		if errors.Is(errLock, port.ErrIncorrectRowsAffected) {
			return IssuedRefreshToken{}, ErrInvalidUserID

		}
		return IssuedRefreshToken{}, err
	}

	token, err := s.generator.GenerateRefreshToken()
	if err != nil {
		return IssuedRefreshToken{}, fmt.Errorf("generate refresh token: %w", fmt.Errorf("generating token: %w", err))
	}

	sessionID := uuid.New()
	expiresAt := time.Now().Add(s.ttl)
	_, errCreate := tokenTx.Create(ctx, domain.CreateRefreshTokenParams{
		UserID:    userID,
		SessionID: sessionID,
		TokenHash: token.TokenHash,
		ExpiresAt: expiresAt,
	})
	if errCreate != nil {
		return IssuedRefreshToken{}, fmt.Errorf("generate refresh token: %w", errCreate)
	}

	if err := tokenTx.Commit(); err != nil {
		return IssuedRefreshToken{}, fmt.Errorf("commit revoke operation: %w", err)
	}
	return IssuedRefreshToken{
		Token:     token.PlainToken,
		ExpiresAt: expiresAt,
	}, nil
}

func (s *refreshTokenService) rollbackTransaction(tokenTx port.RefreshTokenTx, defaultError error) error {
	if err := tokenTx.Rollback(); err != nil {
		return errors.Join(
			defaultError,
			fmt.Errorf("rollback revoke: %w", err),
		)
	}
	return defaultError
}

func (s *refreshTokenService) checkIdempotency(ctx context.Context, key uuid.UUID, userID int64, tokenTx port.RefreshTokenTx) (domain.IdempotencyRecord, error) {
	record, err := tokenTx.GetIdempotencyRecord(ctx, key, userID)
	if err != nil {
		if errors.Is(err, port.ErrIdempotancyRecordDNotFound) {
			return domain.IdempotencyRecord{}, ErrInvalidIdempotencyKey
		}
		return domain.IdempotencyRecord{}, fmt.Errorf("geting idemp record: %w", err)
	}

	if !record.ExpiresAt.After(time.Now()) {
		return record, ErrIdempotencyExpires
	}

	return record, nil
}

func (s *refreshTokenService) Rotate(ctx context.Context, plainToken string, key uuid.UUID) (TokenPair, error) {
	tokenString := strings.TrimSpace(plainToken)
	if tokenString == "" {
		return TokenPair{}, ErrInvalidToken
	}

	tokenHash := s.generator.Hash(tokenString)

	tokenLock, err := s.repository.GetByHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, repository.ErrRefreshTokenNotFound) {
			return TokenPair{}, ErrInvalidToken
		}
		return TokenPair{}, fmt.Errorf("geting user id: %w", err)
	}

	tokenTx, err := s.repository.BeginTx(ctx)
	if err != nil {
		return TokenPair{}, fmt.Errorf("rotate token start transaction: %w", err)
	}

	defer func() {
		_ = tokenTx.Rollback()
	}()

	errLock := tokenTx.LockUser(ctx, tokenLock.UserID)
	if errLock != nil {
		if errors.Is(errLock, port.ErrIncorrectRowsAffected) {
			return TokenPair{}, ErrInvalidUserID
		}
		return TokenPair{}, errLock
	}

	record, err := s.checkIdempotency(ctx, key, tokenLock.UserID, tokenTx)
	switch {
	case errors.Is(err, ErrIdempotencyExpires):

		return TokenPair{}, ErrIdempotencyExpires

	case errors.Is(err, ErrInvalidIdempotencyKey):

		token, err := tokenTx.GetByHashForUpdate(ctx, tokenHash)
		if err != nil {
			fmt.Println("Error in searching: %", err)
			if errors.Is(err, port.ErrRefreshTokenNotFound) {
				return TokenPair{}, ErrInvalidToken
			}
			return TokenPair{}, err
		}

		if token.ReplacedByID != nil {
			err := tokenTx.RevokeSession(ctx, token.SessionID, token.UserID)
			if err != nil {
				return TokenPair{}, fmt.Errorf("revoke session: %w", err)
			}
			if err := tokenTx.Commit(); err != nil {
				return TokenPair{}, fmt.Errorf("commit revoked session: %w", err)
			}
			return TokenPair{}, ErrSessionRevoked
		}

		if token.RevokedAt != nil {
			return TokenPair{}, ErrInvalidToken
		}

		if !token.ExpiresAt.After(time.Now()) {
			return TokenPair{}, ErrInvalidToken
		}

		newRefreshToken, err := s.generator.GenerateRefreshToken()
		if err != nil {
			return TokenPair{}, fmt.Errorf("new token generation: %w", err)
		}

		expiresAt := time.Now().Add(s.ttl)
		createParams := domain.CreateRefreshTokenParams{
			UserID:    token.UserID,
			SessionID: token.SessionID,
			TokenHash: newRefreshToken.TokenHash,
			ExpiresAt: expiresAt,
		}
		createdToken, err := tokenTx.Create(ctx, createParams)
		if err != nil {
			return TokenPair{}, fmt.Errorf("new token creating: %w", err)
		}

		if err := tokenTx.Revoke(ctx, token.ID, createdToken.ID); err != nil {
			return TokenPair{}, fmt.Errorf("revoke old token: %w", err)
		}

		accessToken, err := s.tokenManger.GenerateAccessToken(createdToken.UserID)
		if err != nil {
			return TokenPair{}, fmt.Errorf("access token generation: %w", err)
		}
		now := time.Now()

		idempotencyExpetisAt := time.Now().Add(s.idempotencyTTL)

		tokenPair := TokenPair{
			AccessToken:           accessToken,
			AccessTokenExpiresAt:  now.Add(s.tokenManger.GetTTL()),
			RefreshToken:          newRefreshToken.PlainToken,
			RefreshTokenExpiresAt: createdToken.ExpiresAt,
		}

		hash := sha256.Sum256([]byte(tokenString))
		reqHash := hex.EncodeToString(hash[:])

		data, err := json.Marshal(tokenPair)
		if err != nil {
			return TokenPair{}, fmt.Errorf("marshaling response: %w", err)
		}

		ciphertext, err := s.encryptor.Encrypt(data)
		if err != nil {
			return TokenPair{}, fmt.Errorf("decrypting response: %w", err)
		}

		params := domain.CreateIdempotencyRecordParams{
			UserID:              token.UserID,
			Key:                 key,
			RequestHash:         reqHash,
			ResponseStatus:      201,
			ResponseChipherText: ciphertext,
			ExpiresAt:           idempotencyExpetisAt}

		_, errRecord := tokenTx.CreateIdempotencyRecord(ctx, params)
		if errRecord != nil {
			return TokenPair{}, fmt.Errorf("creating record: %w", errRecord)
		}

		if err := tokenTx.Commit(); err != nil {
			return TokenPair{}, fmt.Errorf("commit revoke operation: %w", err)
		}

		return tokenPair, nil

	case err != nil:
		return TokenPair{}, fmt.Errorf("getting record: %w", err)

	default:
		sum := sha256.Sum256([]byte(tokenString))
		rawBytes := sum[:]
		hexHash := hex.EncodeToString(rawBytes)

		if hexHash != record.RequestHash {
			return TokenPair{}, ErrRequestConflict
		}

		revoked, err := tokenTx.IsSessionRevoked(ctx, tokenLock.SessionID, tokenLock.UserID)
		if err != nil {
			return TokenPair{}, fmt.Errorf("info about session: %w", err)
		}
		if revoked {
			return TokenPair{}, ErrSessionRevoked
		}

		response, err := s.encryptor.Decrypt(record.ResponseChipherText)
		if err != nil {
			return TokenPair{}, fmt.Errorf("decription response: %w", err)
		}

		var result TokenPair
		if err := json.Unmarshal(response, &result); err != nil {
			return TokenPair{}, fmt.Errorf("unmurshulling response: %w", err)
		}

		return result, nil
	}
}

func (s *refreshTokenService) Logout(ctx context.Context, plainToken string) error {
	tokenString := strings.TrimSpace(plainToken)
	if tokenString == "" {
		return ErrInvalidToken
	}

	tokenHash := s.generator.Hash(tokenString)

	tokenLock, err := s.repository.GetByHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, repository.ErrRefreshTokenNotFound) {
			return ErrInvalidUserID
		}
		return fmt.Errorf("geting user id: %w", err)
	}

	tokenTx, err := s.repository.BeginTx(ctx)
	if err != nil {
		return fmt.Errorf("logout: begin transaction: %w", err)
	}

	errLock := tokenTx.LockUser(ctx, tokenLock.UserID)
	if errLock != nil {
		if errors.Is(errLock, port.ErrIncorrectRowsAffected) {
			errRoll := s.rollbackTransaction(tokenTx, ErrInvalidUserID)
			return errRoll
		}
		errRoll := s.rollbackTransaction(tokenTx, err)
		return errRoll
	}

	token, err := tokenTx.GetByHashForUpdate(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, port.ErrRefreshTokenNotFound) {
			errRoll := s.rollbackTransaction(tokenTx, ErrInvalidToken)
			return errRoll
		}

		errRoll := s.rollbackTransaction(tokenTx, err)
		return errRoll
	}

	errRevoke := tokenTx.RevokeSession(ctx, token.SessionID, token.UserID)
	if errRevoke != nil {
		errRoll := s.rollbackTransaction(tokenTx, fmt.Errorf("revoke session: %w", errRevoke))
		return errRoll
	}
	if err := tokenTx.Commit(); err != nil {
		return fmt.Errorf("commit revoked session: %w", err)
	}
	return nil
}

func (s *refreshTokenService) LogoutAll(ctx context.Context, userID int64) error {
	if userID <= 0 {
		return ErrIncorrectUserID
	}

	tokenTx, err := s.repository.BeginTx(ctx)
	if err != nil {
		return fmt.Errorf("rotate token start transaction: %w", err)
	}

	errLock := tokenTx.LockUser(ctx, userID)
	if errLock != nil {
		if errors.Is(errLock, port.ErrIncorrectRowsAffected) {
			errRoll := s.rollbackTransaction(tokenTx, ErrInvalidUserID)
			return errRoll
		}
		errRoll := s.rollbackTransaction(tokenTx, err)
		return errRoll
	}

	errRevoke := tokenTx.RevokeAllByUserID(ctx, userID)
	if errRevoke != nil {
		errRoll := s.rollbackTransaction(tokenTx, err)
		return errRoll
	}

	if err := tokenTx.Commit(); err != nil {
		return fmt.Errorf("commit revoked session: %w", err)
	}
	return nil
}
