package middleware

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"travakos/internal/auth"
)

const (
	UserIDKey string = "user_id"
	RoleKey   string = "role"
)

func RequireRole(jwt *auth.Service, allowedRoles ...int16) func(http.HandlerFunc) http.HandlerFunc {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			authHeader := r.Header.Get("Authorization")
			if authHeader == "" || !strings.HasPrefix(authHeader, "Bearer ") {
				http.Error(w, "Требуется авторизация", http.StatusUnauthorized)
				return
			}

			tokenStr := strings.TrimPrefix(authHeader, "Bearer ")
			claims, err := jwt.ParseToken(tokenStr)
			if err != nil {
				http.Error(w, "Неверный или просроченный токен", http.StatusUnauthorized)
				return
			}

			if len(allowedRoles) > 0 && !slices.Contains(allowedRoles, claims.Role) {
				http.Error(w, "Недостаточно прав для выполнения действия", http.StatusForbidden)
				return
			}

			ctx := context.WithValue(r.Context(), UserIDKey, claims.UserID)
			ctx = context.WithValue(ctx, RoleKey, claims.Role)

			next(w, r.WithContext(ctx))
		}
	}
}
