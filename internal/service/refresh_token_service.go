package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"uuid"

	"github.com/Dima-Vasilenko/task-manager/internal/auth"
	"github.com/Dima-Vasilenko/task-manager/internal/domain"
	"github.com/Dima-Vasilenko/task-manager/internal/port"
)

var (
	ErrInvalidUserID         = errors.New("invalid user id")
	ErrInvalidToken          = errors.New("invalid token")
	ErrSessionRevoked        = errors.New("session revoked")
	ErrIncorrectCreateParams = errors.New("incorrect params to create service")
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
	Rotate(ctx context.Context, plainToken string) (TokenPair, error)
	Logout(ctx context.Context, plainToken string) error
	LogoutAll(ctx context.Context, userID int64) error
}

type refreshTokenService struct {
	repository  TokenRepository
	generator   auth.RefreshTokenGenerator
	tokenManger auth.TokenManager
	ttl         time.Duration
}

func NewRefreshTokenService(repo TokenRepository, generator auth.RefreshTokenGenerator, manager auth.TokenManager, duration time.Duration) (*refreshTokenService, error) {
	if duration <= 0 {
		return nil, ErrIncorrectCreateParams
	}

	if repo == nil || generator == nil || manager == nil {
		return nil, ErrIncorrectCreateParams
	}

	return &refreshTokenService{
		repository:  repo,
		generator:   generator,
		tokenManger: manager,
		ttl:         duration,
	}, nil
}

func (s *refreshTokenService) Issue(ctx context.Context, userID int64) (IssuedRefreshToken, error) {
	if userID <= 0 {
		return IssuedRefreshToken{}, ErrInvalidUserID
	}

	token, err := s.generator.GenerateRefreshToken()
	if err != nil {
		return IssuedRefreshToken{}, fmt.Errorf("generating token: %w", err)
	}

	sessionID := uuid.New()
	expiresAt := time.Now().Add(s.ttl)
	_, errCreate := s.repository.Create(ctx, domain.CreateRefreshTokenParams{
		UserID:    userID,
		SessionID: sessionID,
		TokenHash: token.TokenHash,
		ExpiresAt: expiresAt,
	})
	if errCreate != nil {
		return IssuedRefreshToken{}, fmt.Errorf("save refresh token: %w", errCreate)
	}
	return IssuedRefreshToken{
		Token:     token.PlainToken,
		ExpiresAt: expiresAt,
	}, nil
}

func (s *refreshTokenService) rollbackTransaction(tokenTx port.RefreshTokenTx, defaultError error) error {
	if err := tokenTx.Rollback(); err != nil {
		return fmt.Errorf("rollback revoke: %w", err)
	}
	return defaultError
}

func (s *refreshTokenService) Rotate(ctx context.Context, plainToken string) (TokenPair, error) {
	tokenString := strings.TrimSpace(plainToken)
	if tokenString == "" {
		return TokenPair{}, ErrInvalidToken
	}

	tokenHash := s.generator.Hash(plainToken)
	tokenTx, err := s.repository.BeginTx(ctx)
	if err != nil {
		return TokenPair{}, fmt.Errorf("rotate token start transaction: %w", err)
	}

	token, err := tokenTx.GetByHashForUpdate(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, port.ErrRefreshTokenNotFound) {
			errRoll := s.rollbackTransaction(tokenTx, ErrInvalidToken)
			return TokenPair{}, errRoll
		}

		errRoll := s.rollbackTransaction(tokenTx, err)
		return TokenPair{}, errRoll
	}

	if token.ReplacedByID != nil {
		err := tokenTx.RevokeSession(ctx, token.SessionID)
		if err != nil {
			errRoll := s.rollbackTransaction(tokenTx, fmt.Errorf("revoke session: %w", err))
			return TokenPair{}, errRoll
		}
		if err := tokenTx.Commit(); err != nil {
			return TokenPair{}, fmt.Errorf("commit revoked session: %w", err)
		}
		return TokenPair{}, ErrSessionRevoked
	}

	if token.RevokedAt != nil {
		errRoll := s.rollbackTransaction(tokenTx, ErrInvalidToken)
		return TokenPair{}, errRoll
	}

	if !token.ExpiresAt.After(time.Now()) {
		errRoll := s.rollbackTransaction(tokenTx, ErrInvalidToken)
		return TokenPair{}, errRoll
	}

	newRefreshToken, err := s.generator.GenerateRefreshToken()
	if err != nil {
		errRoll := s.rollbackTransaction(tokenTx, fmt.Errorf("new token generation: %w", err))
		return TokenPair{}, errRoll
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
		if err := tokenTx.Rollback(); err != nil {
			return TokenPair{}, fmt.Errorf("rollback revoke: %w", err)
		}
		return TokenPair{}, fmt.Errorf("new token creating: %w", err)
	}

	if err := tokenTx.Revoke(ctx, token.ID, createdToken.ID); err != nil {
		errRoll := s.rollbackTransaction(tokenTx, fmt.Errorf("revoke old token: %w", err))
		return TokenPair{}, errRoll
	}

	accessToken, err := s.tokenManger.GenerateAccessToken(createdToken.UserID)
	if err != nil {
		errRoll := s.rollbackTransaction(tokenTx, fmt.Errorf("access token generation: %w", err))
		return TokenPair{}, errRoll
	}
	now := time.Now()

	if err := tokenTx.Commit(); err != nil {
		return TokenPair{}, fmt.Errorf("commit revoke operation: %w", err)
	}
	return TokenPair{
		AccessToken:           accessToken,
		AccessTokenExpiresAt:  now.Add(s.tokenManger.GetTTL()),
		RefreshToken:          newRefreshToken.PlainToken,
		RefreshTokenExpiresAt: createdToken.ExpiresAt,
	}, nil
}

func (s *refreshTokenService) Logout(ctx context.Context, plainToken string) error {
	tokenString := strings.TrimSpace(plainToken)
	if tokenString == "" {
		return ErrInvalidToken
	}

	tokenHash := s.generator.Hash(tokenString)

	tokenTx, err := s.repository.BeginTx(ctx)
	if err != nil {
		return fmt.Errorf("logout: begin transaction: %w", err)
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

	errRevoke := tokenTx.RevokeSession(ctx, token.SessionID)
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
