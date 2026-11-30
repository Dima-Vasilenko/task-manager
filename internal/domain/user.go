package domain

import "time"

type User struct {
	ID           int64
	Username     string
	Email        string
	PassowrdHash string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

type RegisterUserParams struct {
	Username string
	Email    string
	Password string
}

type CreateUserParams struct {
	Username     string
	Email        string
	PasswordHash string
}

type LoginUserParams struct {
	Email    string
	Password string
}
