package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"
	"uuid"

	"github.com/Dima-Vasilenko/task-manager/internal/domain"
	"github.com/Dima-Vasilenko/task-manager/internal/http/middleware"
	"github.com/Dima-Vasilenko/task-manager/internal/service"
)

type CreateUserRequest struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

type LoginUserRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type RefreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

type UserResponse struct {
	ID        int64     `json:"id"`
	Username  string    `json:"username"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"created_at,omitempty"`
	UpdatedAt time.Time `json:"updated_at,omitempty"`
}

type LoginRespose struct {
	AccessToken          string       `json:"access_token"`
	AccessTokenExpiresAt time.Time    `json:"access_token_espires_at"`
	RefreshToken         string       `json:"refresh_token"`
	TokenType            string       `json:"token_type"`
	User                 UserResponse `json:"user"`
}

type RevokeResponse struct {
	AccessToken          string    `json:"access_token"`
	AccessTokenExpiresAt time.Time `json:"access_token_espires_at"`
	RefreshToken         string    `json:"refresh_token"`
	TokenType            string    `json:"token_type"`
}

type UserService interface {
	Register(ctx context.Context, req domain.RegisterUserParams) (domain.User, error)
	Login(ctx context.Context, req domain.LoginUserParams) (service.LoginResult, error)
}

type RevokeService interface {
	Rotate(ctx context.Context, plainToken string, key uuid.UUID) (service.TokenPair, error)
	Logout(ctx context.Context, plainToken string) error
	LogoutAll(ctx context.Context, userID int64) error
}

type UserHandler struct {
	userService   UserService
	revokeService RevokeService
}

func NewUserHandler(serv UserService, revServ RevokeService) *UserHandler {
	return &UserHandler{
		userService:   serv,
		revokeService: revServ,
	}
}

func (u *UserHandler) writeJSON(w http.ResponseWriter, status int, data any) error {
	js, err := json.MarshalIndent(data, "", "\t")
	if err != nil {
		return err
	}

	js = append(js, '\n')
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, errWrite := w.Write([]byte(js))
	return errWrite
}

func (u *UserHandler) CreateUserHandler(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	r.Body = http.MaxBytesReader(w, r.Body, 1_048_576)
	decoder := json.NewDecoder(r.Body)

	var req CreateUserRequest
	if err := decoder.Decode(&req); err != nil {
		http.Error(w, "bad request to decode req", http.StatusBadRequest)
		return
	}

	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		http.Error(w, "bad request in decoding", http.StatusBadRequest)
		return
	}

	createUserParams := domain.RegisterUserParams{
		Username: req.Username,
		Email:    req.Email,
		Password: req.Password,
	}

	user, err := u.userService.Register(ctx, createUserParams)
	if errors.Is(err, service.ErrBadUserRequest) {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	if errors.Is(err, service.ErrEmailAlreadyExists) {
		http.Error(w, "email already existed", http.StatusConflict)
		return
	}

	if err != nil {
		log.Printf("CreateUserHandler: registration failed: %v", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	usResponse := UserResponse{
		ID:        user.ID,
		Username:  user.Username,
		Email:     user.Email,
		CreatedAt: user.CreatedAt,
	}

	if err := u.writeJSON(w, http.StatusCreated, usResponse); err != nil {
		log.Printf("Internal server error with code: %v", err)
		return
	}
}

func (u *UserHandler) LoginHandler(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	r.Body = http.MaxBytesReader(w, r.Body, 1_048_576)
	decoder := json.NewDecoder(r.Body)

	var req LoginUserRequest
	if err := decoder.Decode(&req); err != nil {
		http.Error(w, "bad request to decode req", http.StatusBadRequest)
		return
	}

	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		http.Error(w, "bad request in decoding", http.StatusBadRequest)
		return
	}

	loginUserParams := domain.LoginUserParams{
		Email:    req.Email,
		Password: req.Password,
	}

	loginResult, err := u.userService.Login(ctx, loginUserParams)
	if errors.Is(err, service.ErrBadUserRequest) {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	if errors.Is(err, service.ErrIncorrectEmailOrPassword) {
		http.Error(w, "incorrect email or password", http.StatusUnauthorized)
		return
	}

	if err != nil {
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	usResponse := UserResponse{
		ID:        loginResult.User.ID,
		Username:  loginResult.User.Username,
		Email:     loginResult.User.Email,
		CreatedAt: loginResult.User.CreatedAt,
	}

	loginResponse := LoginRespose{
		AccessToken:          loginResult.AccessToken,
		AccessTokenExpiresAt: loginResult.AccessTokenExpiresAt,
		RefreshToken:         loginResult.RefreshToken,
		TokenType:            "Bearer",
		User:                 usResponse,
	}

	if err := u.writeJSON(w, http.StatusOK, loginResponse); err != nil {
		log.Printf("Internal server error with code: %v", err)
		return
	}
}

func (u *UserHandler) RefreshHandler(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	r.Body = http.MaxBytesReader(w, r.Body, 1_048_576)
	decoder := json.NewDecoder(r.Body)

	var plainRefreshToken RefreshRequest
	if err := decoder.Decode(&plainRefreshToken); err != nil {
		http.Error(w, "bad request to decode req", http.StatusBadRequest)
		return
	}

	idempotencyKey, err := uuid.Parse(r.Header.Get("Idempotency-Key"))
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	fmt.Println("ERROR in HANDLER BEFORE: ", err)

	revokeResult, err := u.revokeService.Rotate(ctx, plainRefreshToken.RefreshToken, idempotencyKey)
	fmt.Println("ERROR in HANDLER: ", err)

	if errors.Is(err, service.ErrInvalidToken) || errors.Is(err, service.ErrInvalidUserID) {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	if errors.Is(err, service.ErrRequestConflict) {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	if errors.Is(err, service.ErrIdempotencyExpires) {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	if errors.Is(err, service.ErrSessionRevoked) {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	if err != nil {
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	revokeResponse := RevokeResponse{
		AccessToken:          revokeResult.AccessToken,
		AccessTokenExpiresAt: revokeResult.AccessTokenExpiresAt,
		RefreshToken:         revokeResult.RefreshToken,
		TokenType:            "Bearer",
	}

	if err := u.writeJSON(w, http.StatusCreated, revokeResponse); err != nil {
		log.Printf("Internal server error with code: %v", err)
		return
	}
}

func (u *UserHandler) LogoutHandler(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	r.Body = http.MaxBytesReader(w, r.Body, 1_048_576)
	decoder := json.NewDecoder(r.Body)

	var plainRefreshToken RefreshRequest
	if err := decoder.Decode(&plainRefreshToken); err != nil {
		http.Error(w, "bad request to decode req", http.StatusBadRequest)
		return
	}

	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		http.Error(w, "bad request in decoding", http.StatusBadRequest)
		return
	}

	fmt.Println("OOKKKOOKKK")

	err := u.revokeService.Logout(ctx, plainRefreshToken.RefreshToken)
	if errors.Is(err, service.ErrInvalidToken) || errors.Is(err, service.ErrInvalidUserID) {
		http.Error(w, "bad request", http.StatusUnauthorized)
		return
	}

	fmt.Println("ERRR :", err)

	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (u *UserHandler) LogoutAllHandler(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	userID, ok := middleware.GetUerID(ctx)
	if !ok {
		http.Error(w, "Internal Server error", http.StatusInternalServerError)
		return
	}

	err := u.revokeService.LogoutAll(ctx, userID)
	if errors.Is(err, service.ErrInvalidUserID) {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
