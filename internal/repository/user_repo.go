package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Dima-Vasilenko/task-manager/internal/domain"
	"github.com/jackc/pgx/v5/pgconn"
)

var (
	ErrExistedEmail = errors.New("email already exist")
	ErrUserNotFound = errors.New("user not found")
)

type UserRepository struct {
	db *sql.DB
}

func NewUserRepository(db *sql.DB) *UserRepository {
	return &UserRepository{
		db: db,
	}
}

func (r *UserRepository) CreateUser(ctx context.Context, req domain.CreateUserParams) (domain.User, error) {
	var us domain.User
	query := "INSERT INTO app.users (username, email, password_hash) VALUES ($1, $2, $3) RETURNING id, username, email, created_at, updated_at"
	err := r.db.QueryRowContext(ctx, query, req.Username, req.Email, req.PasswordHash).
		Scan(&us.ID, &us.Username, &us.Email, &us.CreatedAt, &us.UpdatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			switch pgErr.ConstraintName {
			case "users_email_key":
				return domain.User{}, ErrExistedEmail
			}
		}
		return domain.User{}, fmt.Errorf("create user: %w", err)
	}
	return us, nil
}

func (r *UserRepository) GetUserByEmail(ctx context.Context, email string) (domain.User, error) {
	var us domain.User
	query := "SELECT id, username, email, password_hash, created_at, updated_at FROM app.users WHERE email = $1"
	err := r.db.QueryRowContext(ctx, query, email).Scan(&us.ID, &us.Username, &us.Email, &us.PassowrdHash, &us.CreatedAt, &us.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.User{}, ErrUserNotFound
	}

	if err != nil {
		return domain.User{}, err
	}
	return us, nil
}
