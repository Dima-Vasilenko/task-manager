package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/Dima-Vasilenko/task-manager/internal/auth"
)

var userIDKey contextKey = "user_id"

func GetUserID(ctx context.Context) (int64, bool) {
	id, ok := ctx.Value(userIDKey).(int64)
	if !ok {
		return 0, false
	}
	if id <= 0 {
		return 0, false
	}
	return id, true
}

func AuthMiddleware(tokenManager auth.TokenManager) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			header := r.Header.Get("Authorization")
			if header == "" {
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}

			parts := strings.SplitN(header, " ", 2)
			if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || strings.TrimSpace(parts[1]) == "" {
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}

			token := strings.TrimSpace(parts[1])
			id, err := tokenManager.ValidateAccessToken(token)
			if err != nil {
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}

			ctx := context.WithValue(r.Context(), userIDKey, id)
			r = r.WithContext(ctx)

			next.ServeHTTP(w, r)
		})
	}
}
