package integration

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Dima-Vasilenko/task-manager/internal/app"
	"github.com/Dima-Vasilenko/task-manager/internal/auth"
	"github.com/Dima-Vasilenko/task-manager/internal/domain"
	"github.com/Dima-Vasilenko/task-manager/internal/handler"
	"github.com/Dima-Vasilenko/task-manager/internal/http/middleware"
)

func TestConcurrentIdempotancyRequest(t *testing.T) {
	var wg sync.WaitGroup
	db := setUpTestDB(t)
	logger := middleware.New(slog.LevelInfo)
	manager, errL := auth.NewJWTManager([]byte(os.Getenv("JWT_SECRET")), "task-manager", time.Minute*15)
	if errL != nil {
		log.Fatal("error in creating jwt manager, ", errL)
	}
	generator := auth.NewRefreshTokenManager()
	key := "mCyZZ/Ts8sGKECGu8MJ0zlQ3mUQjEUNAeEeIg1uXL8A="
	app := app.NewApplication(db, logger, manager, generator, time.Duration(time.Hour), key, time.Duration(10*time.Hour))

	route := app.Handler()
	loginRes := RegisterAndLoginUser(t, route)
	request := handler.RefreshRequest{RefreshToken: loginRes.RefreshToken}
	body, mErr := json.Marshal(request)
	if mErr != nil {
		t.Fatalf("error in marshalling: %v", mErr)
	}
	uuidKey := uuid.New().String()
	req := httptest.NewRequest(http.MethodPost, "/auth/refresh", bytes.NewBuffer(body))
	req.Header.Set("Idempotency-Key", uuidKey)
	res := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodPost, "/auth/refresh", bytes.NewBuffer(body))
	req2.Header.Set("Idempotency-Key", uuidKey)
	res2 := httptest.NewRecorder()

	start := make(chan struct{})
	ready := make(chan struct{}, 2)

	wg.Add(2)
	go func() {
		defer wg.Done()
		ready <- struct{}{}
		<-start
		route.ServeHTTP(res, req)
	}()
	go func() {
		defer wg.Done()
		ready <- struct{}{}
		<-start
		route.ServeHTTP(res2, req2)
	}()

	<-ready
	<-ready
	close(start)
	wg.Wait()

	var response1, response2 handler.RevokeResponse
	if res.Code != http.StatusCreated {
		t.Fatalf("first request: got status %d, want %d; body: %s",
			res.Code, http.StatusCreated, res.Body.String())
	}
	if res2.Code != http.StatusCreated {
		t.Fatalf("first request: got status %d, want %d; body: %s",
			res2.Code, http.StatusCreated, res2.Body.String())
	}

	if err := json.NewDecoder(res.Body).Decode(&response1); err != nil {
		t.Fatalf("error in marshaling success request")
	}

	if err := json.NewDecoder(res2.Body).Decode(&response2); err != nil {
		t.Fatalf("error in marshaling success request")
	}

	if response1.AccessToken != response2.AccessToken {
		t.Errorf("expect equlince of responses")
	}

	if response1.RefreshToken != response2.RefreshToken {
		t.Errorf("expect equlince of responses")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var token domain.RefreshToken
	tokenHash := generator.Hash(loginRes.RefreshToken)
	errSelect := db.QueryRowContext(ctx, `SELECT id, user_id, session_id, refresh_hash, created_at, expires_at, revoked_at, replaced_by_id
				FROM app.refresh_tokens
				WHERE refresh_hash = $1`, tokenHash).Scan(&token.ID, &token.UserID, &token.SessionID, &token.TokenHash, &token.CreatedAt, &token.ExpiresAt, &token.RevokedAt, &token.ReplacedByID)
	if errSelect != nil {
		t.Fatalf("error in getting token from db: %v", errSelect)
	}

	if token.RevokedAt == nil {
		t.Errorf("expect that source token NOT will be revoked!")
	}

	if token.ReplacedByID == nil {
		t.Errorf("expect that source token NOT will be raplaced!")
	}

	var tokenNew domain.RefreshToken
	tokenHash = generator.Hash(response1.RefreshToken)
	errSelect = db.QueryRowContext(ctx, `SELECT id, user_id, session_id, refresh_hash, created_at, expires_at, revoked_at, replaced_by_id
				FROM app.refresh_tokens
				WHERE refresh_hash = $1`, tokenHash).Scan(&tokenNew.ID, &tokenNew.UserID, &tokenNew.SessionID, &tokenNew.TokenHash, &tokenNew.CreatedAt, &tokenNew.ExpiresAt, &tokenNew.RevokedAt, &tokenNew.ReplacedByID)
	if errSelect != nil {
		t.Fatalf("error in getting new token from db: %v", errSelect)
	}
}

func TestIdempotencyKeyRequestConflict(t *testing.T) {
	db := setUpTestDB(t)
	logger := middleware.New(slog.LevelInfo)
	manager, errL := auth.NewJWTManager([]byte(os.Getenv("JWT_SECRET")), "task-manager", time.Minute*15)
	if errL != nil {
		t.Fatalf("error in creating jwt manager, %v", errL)
	}
	generator := auth.NewRefreshTokenManager()
	key := "mCyZZ/Ts8sGKECGu8MJ0zlQ3mUQjEUNAeEeIg1uXL8A="
	app := app.NewApplication(db, logger, manager, generator, time.Duration(time.Hour), key, time.Duration(10*time.Hour))

	route := app.Handler()
	loginRes := RegisterAndLoginUser(t, route)
	request := handler.RefreshRequest{RefreshToken: loginRes.RefreshToken}
	body, mErr := json.Marshal(request)
	if mErr != nil {
		t.Fatalf("error in marshalling: %v", mErr)
	}
	key1 := uuid.New().String()
	req := httptest.NewRequest(http.MethodPost, "/auth/refresh", bytes.NewBuffer(body))
	req.Header.Set("Idempotency-Key", key1)
	res := httptest.NewRecorder()

	route.ServeHTTP(res, req)

	var successRevoke handler.RevokeResponse
	if res.Code != http.StatusCreated {
		t.Fatalf("recieve: %v, expect: %v", res.Code, http.StatusCreated)
	}

	if err := json.NewDecoder(res.Body).Decode(&successRevoke); err != nil {
		t.Fatalf("error in marshaling success request")
	}

	request2 := handler.RefreshRequest{RefreshToken: successRevoke.RefreshToken}
	body2, _ := json.Marshal(request2)

	req2 := httptest.NewRequest(http.MethodPost, "/auth/refresh", bytes.NewBuffer(body2))
	req2.Header.Set("Idempotency-Key", key1)
	res2 := httptest.NewRecorder()

	route.ServeHTTP(res2, req2)

	if res2.Code != http.StatusBadRequest {
		if res.Code != http.StatusBadRequest {
			t.Fatalf("recieve: %v, expect: %v", res2.Code, http.StatusBadRequest)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var token domain.RefreshToken
	tokenHash := generator.Hash(loginRes.RefreshToken)
	errSelect := db.QueryRowContext(ctx, `SELECT id, user_id, session_id, refresh_hash, created_at, expires_at, revoked_at, replaced_by_id
				FROM app.refresh_tokens
				WHERE refresh_hash = $1`, tokenHash).Scan(&token.ID, &token.UserID, &token.SessionID, &token.TokenHash, &token.CreatedAt, &token.ExpiresAt, &token.RevokedAt, &token.ReplacedByID)
	if errSelect != nil {
		t.Fatalf("error in getting token from db: %v", errSelect)
	}

	if token.RevokedAt == nil {
		t.Errorf("expect that source token will be revoked!")
	}

	if token.ReplacedByID == nil {
		t.Errorf("expect that source token will be raplaced!")
	}

	var tokenNew domain.RefreshToken
	tokenHash = generator.Hash(successRevoke.RefreshToken)
	errSelect = db.QueryRowContext(ctx, `SELECT id, user_id, session_id, refresh_hash, created_at, expires_at, revoked_at, replaced_by_id
				FROM app.refresh_tokens
				WHERE refresh_hash = $1`, tokenHash).Scan(&tokenNew.ID, &tokenNew.UserID, &tokenNew.SessionID, &tokenNew.TokenHash, &tokenNew.CreatedAt, &tokenNew.ExpiresAt, &tokenNew.RevokedAt, &tokenNew.ReplacedByID)
	if errSelect != nil {
		t.Fatalf("error in getting token from db: %v", errSelect)
	}

	if tokenNew.RevokedAt != nil {
		t.Errorf("expect that new token will remain active")
	}

	if *token.ReplacedByID != tokenNew.ID {
		t.Errorf("recieve: %v, expect: %v", *token.ReplacedByID, tokenNew.ID)
	}
}

func TestConcurrentDifferentIdempotencyKeys(t *testing.T) {
	var wg sync.WaitGroup
	db := setUpTestDB(t)
	logger := middleware.New(slog.LevelInfo)
	manager, errL := auth.NewJWTManager([]byte(os.Getenv("JWT_SECRET")), "task-manager", time.Minute*15)
	if errL != nil {
		t.Fatalf("error in creating jwt manager, %v", errL)
	}
	generator := auth.NewRefreshTokenManager()
	key := "mCyZZ/Ts8sGKECGu8MJ0zlQ3mUQjEUNAeEeIg1uXL8A="
	app := app.NewApplication(db, logger, manager, generator, time.Duration(time.Hour), key, time.Duration(10*time.Hour))

	route := app.Handler()
	loginRes := RegisterAndLoginUser(t, route)
	request := handler.RefreshRequest{RefreshToken: loginRes.RefreshToken}
	body, mErr := json.Marshal(request)
	if mErr != nil {
		t.Fatalf("error in marshalling: %v", mErr)
	}
	key1 := uuid.New().String()
	key2 := uuid.New().String()

	req := httptest.NewRequest(http.MethodPost, "/auth/refresh", bytes.NewBuffer(body))
	req.Header.Set("Idempotency-Key", key1)
	res := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodPost, "/auth/refresh", bytes.NewBuffer(body))
	req2.Header.Set("Idempotency-Key", key2)
	res2 := httptest.NewRecorder()

	start := make(chan struct{})
	ready := make(chan struct{}, 2)

	wg.Add(2)
	go func() {
		defer wg.Done()
		ready <- struct{}{}
		<-start
		route.ServeHTTP(res, req)
	}()
	go func() {
		defer wg.Done()
		ready <- struct{}{}
		<-start
		route.ServeHTTP(res2, req2)
	}()

	<-ready
	<-ready
	close(start)
	wg.Wait()

	var successRevoke handler.RevokeResponse
	if res.Code == http.StatusCreated && res2.Code == http.StatusBadRequest {
		if err := json.NewDecoder(res.Body).Decode(&successRevoke); err != nil {
			t.Fatalf("error in marshaling success request")
		}
		if res2.Code != http.StatusBadRequest {
			t.Fatalf("recieve: %v, expect: %v", res2.Code, http.StatusBadRequest)
		}
	}
	if res2.Code == http.StatusCreated && res.Code == http.StatusBadRequest {
		if err := json.NewDecoder(res2.Body).Decode(&successRevoke); err != nil {
			t.Fatalf("error in marshaling success request")
		}
		if res.Code != http.StatusBadRequest {
			t.Fatalf("recieve: %v, expect: %v", res.Code, http.StatusBadRequest)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var token domain.RefreshToken
	tokenHash := generator.Hash(loginRes.RefreshToken)
	errSelect := db.QueryRowContext(ctx, `SELECT id, user_id, session_id, refresh_hash, created_at, expires_at, revoked_at, replaced_by_id
				FROM app.refresh_tokens
				WHERE refresh_hash = $1`, tokenHash).Scan(&token.ID, &token.UserID, &token.SessionID, &token.TokenHash, &token.CreatedAt, &token.ExpiresAt, &token.RevokedAt, &token.ReplacedByID)
	if errSelect != nil {
		t.Fatalf("error in getting token from db: %v", errSelect)
	}

	if token.RevokedAt == nil {
		t.Errorf("expect that source token will be revoked!")
	}

	if token.ReplacedByID == nil {
		t.Errorf("expect that source token will be raplaced!")
	}

	var tokenNew domain.RefreshToken
	tokenHash = generator.Hash(successRevoke.RefreshToken)
	errSelect = db.QueryRowContext(ctx, `SELECT id, user_id, session_id, refresh_hash, created_at, expires_at, revoked_at, replaced_by_id
				FROM app.refresh_tokens
				WHERE refresh_hash = $1`, tokenHash).Scan(&tokenNew.ID, &tokenNew.UserID, &tokenNew.SessionID, &tokenNew.TokenHash, &tokenNew.CreatedAt, &tokenNew.ExpiresAt, &tokenNew.RevokedAt, &tokenNew.ReplacedByID)
	if errSelect != nil {
		t.Fatalf("error in getting token from db: %v", errSelect)
	}

	if tokenNew.RevokedAt == nil {
		t.Errorf("expect that added token will be revoked!")
	}

	if *token.ReplacedByID != tokenNew.ID {
		t.Errorf("recieve: %v, expect: %v", *token.ReplacedByID, tokenNew.ID)
	}
}

func TestCreateTask(t *testing.T) {
	db := setUpTestDB(t)
	logger := middleware.New(slog.LevelInfo)
	manager, errL := auth.NewJWTManager([]byte(os.Getenv("JWT_SECRET")), "task-manager", time.Minute*15)
	if errL != nil {
		log.Fatal("error in creating jwt manager, ", errL)
	}
	generator := auth.NewRefreshTokenManager()
	key := "mCyZZ/Ts8sGKECGu8MJ0zlQ3mUQjEUNAeEeIg1uXL8A="
	app := app.NewApplication(db, logger, manager, generator, time.Duration(time.Hour), key, time.Duration(10*time.Hour))

	route := app.Handler()
	task, _ := CreateTestTask(t, route)
	if task.ID <= 0 {
		t.Errorf("Incorrect task ID:  %v", task.ID)
	}

	if task.Title != "First Task" {
		t.Errorf("Title = %v, ожидали %v", task.Title, "First Task")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var storedTask domain.Task
	errSelect := db.QueryRowContext(ctx, "SELECT id, title, description, importance, completed FROM app.tasks WHERE id = $1", task.ID).Scan(
		&storedTask.ID, &storedTask.Title, &storedTask.Description, &storedTask.Importance, &storedTask.Completed)
	if errSelect != nil {
		t.Fatalf("error in getting task from db: %v", errSelect)
	}

	if storedTask != task {
		t.Error("task from db not equal to task from response")
	}
}

func TestGetTaskByID(t *testing.T) {
	db := setUpTestDB(t)
	logger := middleware.New(slog.LevelInfo)
	manager, errL := auth.NewJWTManager([]byte(os.Getenv("JWT_SECRET")), "task-manager", time.Minute*15)
	if errL != nil {
		log.Fatal("error in creating jwt manager, ", errL)
	}
	generator := auth.NewRefreshTokenManager()
	key := "mCyZZ/Ts8sGKECGu8MJ0zlQ3mUQjEUNAeEeIg1uXL8A="
	app := app.NewApplication(db, logger, manager, generator, time.Duration(time.Hour), key, time.Duration(10*time.Hour))

	route := app.Handler()
	createdTask, tokenHeader := CreateTestTask(t, route)

	url := fmt.Sprintf("/tasks/%d", createdTask.ID)

	req := httptest.NewRequest(http.MethodGet, url, nil)

	req.Header.Set("Authorization", tokenHeader)

	res := httptest.NewRecorder()
	route.ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("status %v, required %v", res.Code, http.StatusOK)
	}

	var task domain.Task
	if err := json.NewDecoder(res.Body).Decode(&task); err != nil {
		t.Fatalf("не удалось распарсить ответ: %v", err)
	}
	if task != createdTask {
		t.Errorf("get task not equal to created task")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var storedTask domain.Task
	err := db.QueryRowContext(ctx, "SELECT id, title, description, importance, completed FROM app.tasks WHERE id = $1", createdTask.ID).Scan(
		&storedTask.ID, &storedTask.Title, &storedTask.Description, &storedTask.Importance, &storedTask.Completed)
	if err != nil {
		t.Fatalf("error in getting task from db: %v", err)
	}

	if storedTask != task {
		t.Error("task from db not equal to task from response")
	}
}

func TestGetTaskByIDFromAnotherUser(t *testing.T) {
	db := setUpTestDB(t)
	logger := middleware.New(slog.LevelInfo)
	manager, errL := auth.NewJWTManager([]byte(os.Getenv("JWT_SECRET")), "task-manager", time.Minute*15)
	if errL != nil {
		log.Fatal("error in creating jwt manager, ", errL)
	}
	generator := auth.NewRefreshTokenManager()
	key := "mCyZZ/Ts8sGKECGu8MJ0zlQ3mUQjEUNAeEeIg1uXL8A="
	app := app.NewApplication(db, logger, manager, generator, time.Duration(time.Hour), key, time.Duration(10*time.Hour))

	route := app.Handler()
	createdTask, tokenHeader1 := CreateTestTask(t, route)
	createdTask2, _ := CreateTestTask(t, route)

	url := fmt.Sprintf("/tasks/%d", createdTask.ID)
	req := httptest.NewRequest(http.MethodGet, url, nil)
	req.Header.Set("Authorization", tokenHeader1)
	res := httptest.NewRecorder()
	route.ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("status %v, required %v", res.Code, http.StatusOK)
	}

	var task domain.Task
	if err := json.NewDecoder(res.Body).Decode(&task); err != nil {
		t.Fatalf("не удалось распарсить ответ: %v", err)
	}
	if task != createdTask {
		t.Errorf("get task not equal to created task")
	}

	url = fmt.Sprintf("/tasks/%d", createdTask2.ID)
	req = httptest.NewRequest(http.MethodGet, url, nil)
	req.Header.Set("Authorization", tokenHeader1)
	res = httptest.NewRecorder()
	route.ServeHTTP(res, req)

	if res.Code != http.StatusNotFound {
		t.Fatalf("status %v, required %v", res.Code, http.StatusUnauthorized)
	}

	url = fmt.Sprintf("/tasks/%d", createdTask2.ID)
	req = httptest.NewRequest(http.MethodDelete, url, nil)
	req.Header.Set("Authorization", tokenHeader1)
	res = httptest.NewRecorder()
	route.ServeHTTP(res, req)

	if res.Code != http.StatusNotFound {
		t.Fatalf("status %v, required %v", res.Code, http.StatusUnauthorized)
	}

	url = fmt.Sprintf("/tasks/%d", createdTask.ID)
	req = httptest.NewRequest(http.MethodDelete, url, nil)
	req.Header.Set("Authorization", tokenHeader1)
	res = httptest.NewRecorder()
	route.ServeHTTP(res, req)

	if res.Code != http.StatusNoContent {
		t.Fatalf("status %v, required %v", res.Code, http.StatusNoContent)
	}
}

func TestUpdateTask(t *testing.T) {
	db := setUpTestDB(t)
	logger := middleware.New(slog.LevelInfo)
	manager, errL := auth.NewJWTManager([]byte(os.Getenv("JWT_SECRET")), "task-manager", time.Minute*15)
	if errL != nil {
		log.Fatal("error in creating jwt manager, ", errL)
	}
	generator := auth.NewRefreshTokenManager()
	key := "mCyZZ/Ts8sGKECGu8MJ0zlQ3mUQjEUNAeEeIg1uXL8A="
	app := app.NewApplication(db, logger, manager, generator, time.Duration(time.Hour), key, time.Duration(10*time.Hour))

	route := app.Handler()
	createdTask, header := CreateTestTask(t, route)

	title := "New title"
	importance := 9
	taskReq := handler.UpdateTaskRequest{Title: &title, Importance: &importance}
	body, _ := json.Marshal(taskReq)

	url := fmt.Sprintf("/tasks/%d", createdTask.ID)

	req := httptest.NewRequest(http.MethodPatch, url, bytes.NewBuffer(body))
	req.Header.Set("Authorization", header)
	res := httptest.NewRecorder()

	route.ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("status %v, required %v", res.Code, http.StatusOK)
	}

	var task domain.Task
	if err := json.NewDecoder(res.Body).Decode(&task); err != nil {
		t.Fatalf("не удалось распарсить ответ: %v", err)
	}

	if task.Title != title {
		t.Errorf("title = %v, ожидали %v", task.Title, title)
	}

	if task.Importance != importance {
		t.Errorf("importance = %v, ожидали %v", task.Importance, importance)
	}

	if task.ID != createdTask.ID {
		t.Errorf("incorrect task id: %v, expected %v", task.ID, createdTask.ID)
	}

	if task.Description != "10 byn" {
		t.Errorf("expected: %v, recive: %v", "10 byn", task.Description)
	}

	if task.Completed != false {
		t.Error("completed shouldn't changed")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var storedTask domain.Task
	err := db.QueryRowContext(ctx, "SELECT id, title, description, importance, completed FROM app.tasks WHERE id = $1", createdTask.ID).Scan(
		&storedTask.ID, &storedTask.Title, &storedTask.Description, &storedTask.Importance, &storedTask.Completed)
	if err != nil {
		t.Fatalf("error in getting task from db: %v", err)
	}

	if storedTask != task {
		t.Error("task from db not equal to task from response")
	}
}

func TestDeleteTask(t *testing.T) {
	db := setUpTestDB(t)
	logger := middleware.New(slog.LevelInfo)
	manager, errL := auth.NewJWTManager([]byte(os.Getenv("JWT_SECRET")), "task-manager", time.Minute*15)
	if errL != nil {
		log.Fatal("error in creating jwt manager, ", errL)
	}
	generator := auth.NewRefreshTokenManager()
	key := "mCyZZ/Ts8sGKECGu8MJ0zlQ3mUQjEUNAeEeIg1uXL8A="
	app := app.NewApplication(db, logger, manager, generator, time.Duration(time.Hour), key, time.Duration(10*time.Hour))

	route := app.Handler()
	createdTask, header := CreateTestTask(t, route)

	url := fmt.Sprintf("/tasks/%d", createdTask.ID)

	req := httptest.NewRequest(http.MethodDelete, url, nil)
	req.Header.Set("Authorization", header)
	res := httptest.NewRecorder()

	route.ServeHTTP(res, req)

	if res.Code != http.StatusNoContent {
		t.Fatalf("status %v, required %v", res.Code, http.StatusNoContent)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var storedTask domain.Task
	err := db.QueryRowContext(ctx, "SELECT id, title, description, importance, completed FROM app.tasks WHERE id = $1", createdTask.ID).Scan(
		&storedTask.ID, &storedTask.Title, &storedTask.Description, &storedTask.Importance, &storedTask.Completed)
	if !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("task was not deleted from bd")
	}
}

func TestLogout(t *testing.T) {
	db := setUpTestDB(t)
	logger := middleware.New(slog.LevelInfo)
	manager, errL := auth.NewJWTManager([]byte(os.Getenv("JWT_SECRET")), "task-manager", time.Minute*15)
	if errL != nil {
		log.Fatal("error in creating jwt manager, ", errL)
	}
	generator := auth.NewRefreshTokenManager()
	key := "mCyZZ/Ts8sGKECGu8MJ0zlQ3mUQjEUNAeEeIg1uXL8A="
	app := app.NewApplication(db, logger, manager, generator, time.Duration(time.Hour), key, time.Duration(10*time.Hour))

	route := app.Handler()
	loginRes := RegisterAndLoginUser(t, route)
	request := handler.RefreshRequest{RefreshToken: loginRes.RefreshToken}
	body, mErr := json.Marshal(request)
	if mErr != nil {
		t.Fatalf("error in marshalling: %v", mErr)
	}
	req := httptest.NewRequest(http.MethodPost, "/auth/logout", bytes.NewBuffer(body))
	res := httptest.NewRecorder()

	route.ServeHTTP(res, req)

	if res.Code != http.StatusNoContent {
		t.Fatalf("recieve: %v, expect: %v", res.Code, http.StatusNoContent)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var sessionID uuid.UUID
	hash := generator.Hash(loginRes.RefreshToken)
	row, errSession := db.QueryContext(ctx, `SELECT session_id
				FROM app.refresh_tokens
				WHERE refresh_hash = $1`, hash)
	if errSession != nil {
		t.Fatalf("error in getting token session from db: %v", errSession)
	}

	if row.Next() {
		if err := row.Scan(&sessionID); err != nil {
			t.Fatalf("error in getting token from db: %v", err)
		}
	}

	var tokens []domain.RefreshToken
	rows, errSelect := db.QueryContext(ctx, `SELECT revoked_at
				FROM app.refresh_tokens
				WHERE session_id = $1`, sessionID)

	if errSelect != nil {
		t.Fatalf("error in getting token from db: %v", errSelect)
	}

	for rows.Next() {
		var tok domain.RefreshToken
		if err := rows.Scan(&tok.RevokedAt); err != nil {
			t.Fatalf("error in getting token from db: %v", errSelect)
		}
		tokens = append(tokens, tok)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("error in getting token from db: %v", errSelect)
	}

	for _, token := range tokens {
		if token.RevokedAt == nil {
			t.Errorf("recieve:  %v but expect not nill revoked time", token.RevokedAt)
		}
	}
}

func TestLogoutRevokedToken(t *testing.T) {
	db := setUpTestDB(t)
	logger := middleware.New(slog.LevelInfo)
	manager, errL := auth.NewJWTManager([]byte(os.Getenv("JWT_SECRET")), "task-manager", time.Minute*15)
	if errL != nil {
		log.Fatal("error in creating jwt manager, ", errL)
	}
	generator := auth.NewRefreshTokenManager()
	key := "mCyZZ/Ts8sGKECGu8MJ0zlQ3mUQjEUNAeEeIg1uXL8A="
	app := app.NewApplication(db, logger, manager, generator, time.Duration(time.Hour), key, time.Duration(10*time.Hour))

	route := app.Handler()
	loginRes := RegisterAndLoginUser(t, route)
	request := handler.RefreshRequest{RefreshToken: loginRes.RefreshToken}
	body, mErr := json.Marshal(request)
	if mErr != nil {
		t.Fatalf("error in marshalling: %v", mErr)
	}

	key1 := uuid.New().String()
	req := httptest.NewRequest(http.MethodPost, "/auth/refresh", bytes.NewBuffer(body))
	req.Header.Set("Idempotency-Key", key1)
	res := httptest.NewRecorder()

	route.ServeHTTP(res, req)

	if res.Code != http.StatusCreated {
		t.Fatalf("recieve: %v, expect: %v", res.Code, http.StatusCreated)
	}

	req = httptest.NewRequest(http.MethodPost, "/auth/logout", bytes.NewBuffer(body))
	res = httptest.NewRecorder()

	route.ServeHTTP(res, req)

	if res.Code != http.StatusNoContent {
		t.Fatalf("recieve: %v, expect: %v", res.Code, http.StatusNoContent)
	}
}

func TestLogoutUnknownToken(t *testing.T) {
	db := setUpTestDB(t)
	logger := middleware.New(slog.LevelInfo)
	manager, errL := auth.NewJWTManager([]byte(os.Getenv("JWT_SECRET")), "task-manager", time.Minute*15)
	if errL != nil {
		log.Fatal("error in creating jwt manager, ", errL)
	}
	generator := auth.NewRefreshTokenManager()
	key := "mCyZZ/Ts8sGKECGu8MJ0zlQ3mUQjEUNAeEeIg1uXL8A="
	app := app.NewApplication(db, logger, manager, generator, time.Duration(time.Hour), key, time.Duration(10*time.Hour))

	route := app.Handler()
	RegisterAndLoginUser(t, route)
	request := handler.RefreshRequest{RefreshToken: "unknown user token"}
	body, mErr := json.Marshal(request)
	if mErr != nil {
		t.Fatalf("error in marshalling: %v", mErr)
	}

	req := httptest.NewRequest(http.MethodPost, "/auth/logout", bytes.NewBuffer(body))
	res := httptest.NewRecorder()

	route.ServeHTTP(res, req)

	if res.Code != http.StatusUnauthorized {
		t.Fatalf("recieve: %v, expect: %v", res.Code, http.StatusUnauthorized)
	}
}

func TestLogoutAll(t *testing.T) {
	db := setUpTestDB(t)
	logger := middleware.New(slog.LevelInfo)
	manager, errL := auth.NewJWTManager([]byte(os.Getenv("JWT_SECRET")), "task-manager", time.Minute*15)
	if errL != nil {
		log.Fatal("error in creating jwt manager, ", errL)
	}
	generator := auth.NewRefreshTokenManager()
	key := "mCyZZ/Ts8sGKECGu8MJ0zlQ3mUQjEUNAeEeIg1uXL8A="
	app := app.NewApplication(db, logger, manager, generator, time.Duration(time.Hour), key, time.Duration(10*time.Hour))

	route := app.Handler()
	mail := RegisterUser(t, route)
	loginRes1 := LoginUser(t, route, mail)
	loginRes2 := LoginUser(t, route, mail)
	tokenHeader := fmt.Sprintf("Bearer %v", loginRes1.AccessToken)
	req := httptest.NewRequest(http.MethodPost, "/auth/logout-all", nil)
	req.Header.Set("Authorization", tokenHeader)
	res := httptest.NewRecorder()

	route.ServeHTTP(res, req)

	if res.Code != http.StatusNoContent {
		t.Fatalf("recieve: %v, expect: %v", res.Code, http.StatusNoContent)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	hash := generator.Hash(loginRes1.RefreshToken)
	var revokedAt *time.Time
	row, errSession := db.QueryContext(ctx, `SELECT revoked_at
				FROM app.refresh_tokens
				WHERE refresh_hash = $1`, hash)
	if errSession != nil {
		t.Fatalf("error in getting token session from db: %v", errSession)
	}

	if row.Next() {
		if err := row.Scan(&revokedAt); err != nil {
			t.Fatalf("error in getting token from db: %v", err)
		}
	}

	var revokedAt2 *time.Time
	hash = generator.Hash(loginRes2.RefreshToken)
	row, errSession = db.QueryContext(ctx, `SELECT revoked_at
				FROM app.refresh_tokens
				WHERE refresh_hash = $1`, hash)
	if errSession != nil {
		t.Fatalf("error in getting token session from db: %v", errSession)
	}

	if row.Next() {
		if err := row.Scan(&revokedAt2); err != nil {
			t.Fatalf("error in getting token from db: %v", err)
		}
	}

	if revokedAt == nil {
		t.Errorf("recieve:  %v but expect not nill revoked time", revokedAt)
	}

	if revokedAt2 == nil {
		t.Errorf("recieve:  %v but expect not nill revoked time", revokedAt2)
	}
}

func TestLogoutAllWithoutAuthentification(t *testing.T) {
	db := setUpTestDB(t)
	logger := middleware.New(slog.LevelInfo)
	manager, errL := auth.NewJWTManager([]byte(os.Getenv("JWT_SECRET")), "task-manager", time.Minute*15)
	if errL != nil {
		log.Fatal("error in creating jwt manager, ", errL)
	}
	generator := auth.NewRefreshTokenManager()
	key := "mCyZZ/Ts8sGKECGu8MJ0zlQ3mUQjEUNAeEeIg1uXL8A="
	app := app.NewApplication(db, logger, manager, generator, time.Duration(time.Hour), key, time.Duration(10*time.Hour))

	route := app.Handler()
	RegisterAndLoginUser(t, route)
	req := httptest.NewRequest(http.MethodPost, "/auth/logout-all", nil)
	res := httptest.NewRecorder()

	route.ServeHTTP(res, req)

	if res.Code != http.StatusUnauthorized {
		t.Fatalf("recieve: %v, expect: %v", res.Code, http.StatusUnauthorized)
	}
}

func TestRotateAndLogoutAllConcurrent(t *testing.T) {
	var wg sync.WaitGroup
	db := setUpTestDB(t)
	logger := middleware.New(slog.LevelInfo)
	manager, errL := auth.NewJWTManager([]byte(os.Getenv("JWT_SECRET")), "task-manager", time.Minute*15)
	if errL != nil {
		log.Fatal("error in creating jwt manager, ", errL)
	}
	generator := auth.NewRefreshTokenManager()
	key := "mCyZZ/Ts8sGKECGu8MJ0zlQ3mUQjEUNAeEeIg1uXL8A="
	app := app.NewApplication(db, logger, manager, generator, time.Duration(time.Hour), key, time.Duration(10*time.Hour))

	route := app.Handler()
	loginRes := RegisterAndLoginUser(t, route)
	request := handler.RefreshRequest{RefreshToken: loginRes.RefreshToken}
	body, mErr := json.Marshal(request)
	if mErr != nil {
		t.Fatalf("error in marshalling: %v", mErr)
	}
	req := httptest.NewRequest(http.MethodPost, "/auth/refresh", bytes.NewBuffer(body))
	res := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodPost, "/auth/logout-all", nil)
	tokenHeader := fmt.Sprintf("Bearer %v", loginRes.AccessToken)
	req2.Header.Set("Authorization", tokenHeader)
	res2 := httptest.NewRecorder()

	start := make(chan struct{})
	ready := make(chan struct{}, 2)

	wg.Add(2)
	go func() {
		defer wg.Done()
		ready <- struct{}{}
		<-start
		route.ServeHTTP(res, req)
	}()
	go func() {
		defer wg.Done()
		ready <- struct{}{}
		<-start
		route.ServeHTTP(res2, req2)
	}()

	<-ready
	<-ready
	close(start)
	wg.Wait()

	if res.Code != http.StatusCreated && res.Code != http.StatusBadRequest {
		t.Fatalf("unexpected rotate status: %v", res.Code)
	}

	if res2.Code != http.StatusNoContent {
		t.Fatalf("recieve: %v, expect: %v", res2.Code, http.StatusNoContent)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var userID int64
	hash := generator.Hash(loginRes.RefreshToken)
	errSession := db.QueryRowContext(ctx, `SELECT user_id
				FROM app.refresh_tokens
				WHERE refresh_hash = $1`, hash).Scan(&userID)
	if errSession != nil {
		t.Fatalf("error in getting token session from db: %v", errSession)
	}

	var count int
	errSelect := db.QueryRowContext(ctx, `SELECT COUNT(*)revoked_at
				FROM app.refresh_tokens
				WHERE user_id = $1 AND revoked_at IS NULL`, userID).Scan(&count)
	if errSelect != nil {
		t.Errorf("error in gting count: %v", errSelect)
	}

	if count != 0 {
		t.Errorf("recieve:  %v but expect %v", count, 0)
	}
}

func TestRotateAndLogoutConcurrent(t *testing.T) {
	var wg sync.WaitGroup
	db := setUpTestDB(t)
	logger := middleware.New(slog.LevelInfo)
	manager, errL := auth.NewJWTManager([]byte(os.Getenv("JWT_SECRET")), "task-manager", time.Minute*15)
	if errL != nil {
		log.Fatal("error in creating jwt manager, ", errL)
	}
	generator := auth.NewRefreshTokenManager()
	key := "mCyZZ/Ts8sGKECGu8MJ0zlQ3mUQjEUNAeEeIg1uXL8A="
	app := app.NewApplication(db, logger, manager, generator, time.Duration(time.Hour), key, time.Duration(10*time.Hour))

	route := app.Handler()
	loginRes := RegisterAndLoginUser(t, route)
	request := handler.RefreshRequest{RefreshToken: loginRes.RefreshToken}
	body, mErr := json.Marshal(request)
	if mErr != nil {
		t.Fatalf("error in marshalling: %v", mErr)
	}
	req := httptest.NewRequest(http.MethodPost, "/auth/refresh", bytes.NewBuffer(body))
	res := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodPost, "/auth/logout", bytes.NewBuffer(body))
	res2 := httptest.NewRecorder()

	start1 := make(chan struct{})
	start2 := make(chan struct{})
	ready := make(chan struct{}, 2)

	wg.Add(2)
	go func() {
		defer wg.Done()
		ready <- struct{}{}
		<-start1
		route.ServeHTTP(res, req)
	}()
	go func() {
		defer wg.Done()
		ready <- struct{}{}
		<-start2
		route.ServeHTTP(res2, req2)
	}()

	<-ready
	<-ready
	close(start2)
	close(start1)
	wg.Wait()

	if res.Code != http.StatusBadRequest && res.Code != http.StatusCreated {
		t.Fatalf("ubexpected status in rotation: %v", res.Code)
	}

	if res2.Code != http.StatusNoContent {
		t.Fatalf("recieve: %v, expect: %v", res2.Code, http.StatusNoContent)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var userID int64
	hash := generator.Hash(loginRes.RefreshToken)
	errSession := db.QueryRowContext(ctx, `SELECT user_id
				FROM app.refresh_tokens
				WHERE refresh_hash = $1`, hash).Scan(&userID)
	if errSession != nil {
		t.Fatalf("error in getting token session from db: %v", errSession)
	}

	var count int
	errSelect := db.QueryRowContext(ctx, `SELECT COUNT(*)revoked_at
				FROM app.refresh_tokens
				WHERE user_id = $1 AND revoked_at IS NULL`, userID).Scan(&count)
	if errSelect != nil {
		t.Errorf("error in gting count: %v", errSelect)
	}

	if count != 0 {
		t.Errorf("recieve:  %v but expect %v", count, 0)
	}
}
