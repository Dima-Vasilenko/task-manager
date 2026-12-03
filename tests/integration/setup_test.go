package integration

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/Dima-Vasilenko/task-manager/internal/domain"
	"github.com/Dima-Vasilenko/task-manager/internal/handler"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/joho/godotenv"
)

func setUpTestDB(t *testing.T) *sql.DB {
	t.Helper()

	if err := godotenv.Load("../../.env"); err != nil {
		log.Println("Файл .env не найден, используем системные переменные")
	}

	connStr := os.Getenv("TEST_DATABASE_URL")
	if connStr == "" {
		t.Skip("test database is not set")
	}

	db, err := sql.Open("pgx", connStr)
	if err != nil {
		t.Fatalf("error %v", err)
	}

	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("filed to close database %v", err)
		}
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		t.Fatalf("no connection sets %v", err)
	}

	_, errClear := db.ExecContext(ctx, "TRUNCATE TABLE app.tasks RESTART IDENTITY CASCADE")
	if errClear != nil {
		t.Errorf("can't clear table %v", err)
	}

	return db
}

func RegisterUser(t *testing.T, route http.Handler) string {
	t.Helper()
	email := fmt.Sprintf("test-%d@gmail.com", time.Now().UnixNano())
	payload := handler.CreateUserRequest{Username: "Test User", Email: email, Password: "1234qwer"}
	body, mErr := json.Marshal(payload)
	if mErr != nil {
		t.Fatalf("error in marshalling: %v", mErr)
	}

	req := httptest.NewRequest(http.MethodPost, "/auth/register", bytes.NewBuffer(body))
	res := httptest.NewRecorder()

	route.ServeHTTP(res, req)

	if res.Code != http.StatusCreated {
		t.Fatalf("recieve: %v, expect: %v", res.Code, http.StatusCreated)
	}

	var user handler.UserResponse
	if err := json.NewDecoder(res.Body).Decode(&user); err != nil {
		t.Fatalf("не удалось распарсить ответ: %v", err)
	}

	return user.Email
}

func LoginUser(t *testing.T, route http.Handler, email string) handler.LoginResponse {
	t.Helper()
	payload2 := handler.LoginUserRequest{Email: email, Password: "1234qwer"}
	body, mErr := json.Marshal(payload2)
	if mErr != nil {
		t.Fatalf("error in marshalling: %v", mErr)
	}

	req := httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewBuffer(body))
	res := httptest.NewRecorder()

	route.ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("recieve: %v, expect: %v", res.Code, http.StatusOK)
	}

	var logUser handler.LoginResponse
	if err := json.NewDecoder(res.Body).Decode(&logUser); err != nil {
		t.Fatalf("не удалось распарсить ответ: %v", err)
	}

	return logUser
}

func RegisterAndLoginUser(t *testing.T, route http.Handler) handler.LoginResponse {
	t.Helper()
	email := fmt.Sprintf("test-%d@gmail.com", time.Now().UnixNano())
	payload := handler.CreateUserRequest{Username: "Test User", Email: email, Password: "1234qwer"}
	body, mErr := json.Marshal(payload)
	if mErr != nil {
		t.Fatalf("error in marshalling: %v", mErr)
	}

	req := httptest.NewRequest(http.MethodPost, "/auth/register", bytes.NewBuffer(body))
	res := httptest.NewRecorder()

	route.ServeHTTP(res, req)

	if res.Code != http.StatusCreated {
		t.Fatalf("recieve: %v, expect: %v", res.Code, http.StatusCreated)
	}

	var user handler.UserResponse
	if err := json.NewDecoder(res.Body).Decode(&user); err != nil {
		t.Fatalf("не удалось распарсить ответ: %v", err)
	}

	payload2 := handler.LoginUserRequest{Email: user.Email, Password: "1234qwer"}
	body, mErr = json.Marshal(payload2)
	if mErr != nil {
		t.Fatalf("error in marshalling: %v", mErr)
	}

	req = httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewBuffer(body))
	res = httptest.NewRecorder()

	route.ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("recieve: %v, expect: %v", res.Code, http.StatusOK)
	}

	var logUser handler.LoginResponse
	if err := json.NewDecoder(res.Body).Decode(&logUser); err != nil {
		t.Fatalf("не удалось распарсить ответ: %v", err)
	}

	return logUser
}

func CreateTestTask(t *testing.T, route http.Handler) (domain.Task, string) {
	t.Helper()
	payload := handler.CreateTaskRequest{Title: "First Task", Description: "10 byn", Importance: 4}
	body, mErr := json.Marshal(payload)
	if mErr != nil {
		t.Fatalf("error in marshalling: %v", mErr)
	}

	req := httptest.NewRequest(http.MethodPost, "/tasks", bytes.NewBuffer(body))
	res := httptest.NewRecorder()

	token := RegisterAndLoginUser(t, route)
	tokenHeader := fmt.Sprintf("Bearer %v", token.AccessToken)

	req.Header.Set("Authorization", tokenHeader)

	route.ServeHTTP(res, req)

	if res.Code != http.StatusCreated {
		t.Fatalf("status %v, required %v", res.Code, http.StatusCreated)
	}

	if res.Header().Get("X-Request-ID") == "" {
		t.Fatalf("resuest_id is empty: %v", res.Header().Get("X-Request-ID"))
	}

	var task domain.Task
	if err := json.NewDecoder(res.Body).Decode(&task); err != nil {
		t.Fatalf("не удалось распарсить ответ: %v", err)
	}
	return task, tokenHeader
}
