package service

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"github.com/Dima-Vasilenko/task-manager/internal/auth"
	"github.com/Dima-Vasilenko/task-manager/internal/domain"
	"github.com/Dima-Vasilenko/task-manager/internal/repository"
	"github.com/alexedwards/argon2id"
)

var dummyHash string

func init() {
	hash, err := argon2id.CreateHash("some_Dummy-Hash", argon2id.DefaultParams)
	if err != nil {
		panic(err)
	}
	dummyHash = hash
}

var (
	ErrBadUserRequest           = errors.New("bad user request")
	ErrEmailAlreadyExists       = errors.New("email already exists")
	ErrUserNotFound             = errors.New("user not found")
	ErrIncorrectEmailOrPassword = errors.New("incorrect email or password")
)

type LoginResult struct {
	User                  domain.User
	AccessToken           string
	AccessTokenExpiresAt  time.Time
	RefreshToken          string
	RefreshTokenExpiresAT time.Time
}

type UserRepository interface {
	CreateUser(ctx context.Context, req domain.CreateUserParams) (domain.User, error)
	GetUserByEmail(ctx context.Context, email string) (domain.User, error)
}

type UserService struct {
	userRepo            UserRepository
	tokenManger         auth.TokenManager
	refreshTokenService RefreshTokenService
}

func NewUserService(repo UserRepository, manager auth.TokenManager, serv RefreshTokenService) *UserService {
	return &UserService{
		userRepo:            repo,
		tokenManger:         manager,
		refreshTokenService: serv,
	}
}

func (us *UserService) Register(ctx context.Context, req domain.RegisterUserParams) (domain.User, error) {
	req.Username = strings.TrimSpace(req.Username)
	if req.Username == "" || len(req.Username) > 50 {
		return domain.User{}, ErrBadUserRequest
	}

	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	if req.Email == "" || len(req.Email) > 255 {
		return domain.User{}, ErrBadUserRequest
	}

	addr, err := mail.ParseAddress(req.Email)
	if err != nil {
		return domain.User{}, ErrBadUserRequest
	}
	if addr.Address != req.Email {
		return domain.User{}, ErrBadUserRequest
	}

	if len(req.Password) < 8 || len(req.Password) > 1024 {
		return domain.User{}, ErrBadUserRequest
	}

	hash, err := argon2id.CreateHash(req.Password, argon2id.DefaultParams)
	if err != nil {
		return domain.User{}, err
	}

	createReq := domain.CreateUserParams{
		Username:     req.Username,
		Email:        req.Email,
		PasswordHash: hash,
	}

	user, err := us.userRepo.CreateUser(ctx, createReq)
	if errors.Is(err, repository.ErrExistedEmail) {
		return domain.User{}, ErrEmailAlreadyExists
	}

	return user, err
}

func (us *UserService) Login(ctx context.Context, req domain.LoginUserParams) (LoginResult, error) {
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	if req.Email == "" || req.Password == "" || len(req.Password) > 1024 {
		return LoginResult{}, ErrBadUserRequest
	}

	user, err := us.userRepo.GetUserByEmail(ctx, req.Email)
	if errors.Is(err, repository.ErrUserNotFound) {
		argon2id.ComparePasswordAndHash(req.Password, dummyHash)
		return LoginResult{}, ErrIncorrectEmailOrPassword
	}

	if err != nil {
		return LoginResult{}, err
	}

	match, err := argon2id.ComparePasswordAndHash(req.Password, user.PassowrdHash)
	if err != nil {
		return LoginResult{}, err
	}

	if !match {
		return LoginResult{}, ErrIncorrectEmailOrPassword
	}

	token, err := us.tokenManger.GenerateAccessToken(user.ID)
	if err != nil {
		return LoginResult{}, err
	}
	now := time.Now()

	issuedRefreshedToken, err := us.refreshTokenService.Issue(ctx, user.ID)
	if err != nil {
		return LoginResult{}, fmt.Errorf("recieving refresh token: %w", err)
	}

	return LoginResult{
		User:                  user,
		AccessToken:           token,
		AccessTokenExpiresAt:  now.Add(us.tokenManger.GetTTL()),
		RefreshToken:          issuedRefreshedToken.Token,
		RefreshTokenExpiresAT: issuedRefreshedToken.ExpiresAt,
	}, nil
}
