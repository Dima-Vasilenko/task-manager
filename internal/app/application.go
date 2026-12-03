package app

import (
	"database/sql"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/Dima-Vasilenko/task-manager/internal/auth"
	"github.com/Dima-Vasilenko/task-manager/internal/config"
	"github.com/Dima-Vasilenko/task-manager/internal/handler"
	"github.com/Dima-Vasilenko/task-manager/internal/http/middleware"
	"github.com/Dima-Vasilenko/task-manager/internal/repository"
	"github.com/Dima-Vasilenko/task-manager/internal/security"
	"github.com/Dima-Vasilenko/task-manager/internal/service"
)

type Application struct {
	tasksHandler    *handler.TaskHandler
	registerHandler *handler.UserHandler
	logger          *slog.Logger
	tokenManager    auth.TokenManager
}

func NewApplication(db *sql.DB, cfg config.Config) (*Application, error) {

	logger := middleware.New(slog.LevelInfo)
	manager, err := auth.NewJWTManager([]byte(cfg.JWTSecret), "task-manager", time.Minute*15)
	if err != nil {
		return nil, fmt.Errorf("create jwt manager, %v", err)
	}
	generator := auth.NewRefreshTokenManager()

	repo := repository.NewTaskRepository(db)
	taskService := service.NewTaskService(repo)

	userRepo := repository.NewUserRepository(db)
	refreshRepo := repository.NewRefreshTokenRepository(db)

	encryptor, err := security.NewResponseEncryptor(cfg.EncryptionKey)
	if err != nil {
		return nil, fmt.Errorf("error in creating encryptor: %v", err)
	}

	refreshService, err := service.NewRefreshTokenService(refreshRepo, generator, manager, cfg.TTL, encryptor, cfg.IdempotencyTTL)
	if err != nil {
		return nil, fmt.Errorf("error in creating refresh service: %v", err)
	}

	userService := service.NewUserService(userRepo, manager, refreshService)

	return &Application{
		tasksHandler:    handler.NewTaskHandler(taskService),
		registerHandler: handler.NewUserHandler(userService, refreshService),
		logger:          logger,
		tokenManager:    manager,
	}, nil
}

func (a *Application) PrivateRoutes() http.Handler {

	mux := http.NewServeMux()
	mux.HandleFunc("GET /tasks", a.tasksHandler.TaskHandler)
	mux.HandleFunc("POST /tasks", a.tasksHandler.CreateTaskHandler)
	mux.HandleFunc("GET /tasks/{id}", a.tasksHandler.TaskByIDHandler)
	mux.HandleFunc("PATCH /tasks/{id}", a.tasksHandler.UpdateTaskHandler)
	mux.HandleFunc("DELETE /tasks/{id}", a.tasksHandler.DeleteTaskHandler)
	mux.HandleFunc("POST /auth/logout-all", a.registerHandler.LogoutAllHandler)

	return middleware.AuthMiddleware(a.tokenManager)(mux)
}

func (a *Application) Route() *http.ServeMux {

	mux := http.NewServeMux()
	handler := a.PrivateRoutes()

	mux.Handle("/tasks", handler)
	mux.Handle("/tasks/", handler)
	mux.Handle("/auth/", handler)

	mux.HandleFunc("POST /auth/register", a.registerHandler.CreateUserHandler)
	mux.HandleFunc("POST /auth/login", a.registerHandler.LoginHandler)
	mux.HandleFunc("GET /health", a.tasksHandler.HealthHandler)
	mux.HandleFunc("POST /auth/refresh", a.registerHandler.RefreshHandler)
	mux.HandleFunc("POST /auth/logout", a.registerHandler.LogoutHandler)

	return mux
}

func (a *Application) Handler() http.Handler {
	handl := a.Route()

	handler := middleware.Chain(
		handl,
		middleware.RecoveryMiddleware(a.logger),
		middleware.RequestIDMiddleware(middleware.GenerateRequestID),
		middleware.LoggingMiddleware(a.logger),
	)
	return handler
}
