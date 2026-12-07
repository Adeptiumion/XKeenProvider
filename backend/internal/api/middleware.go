package api

import (
	"errors"
	"net/http"
	"strings"

	"xkeen-provider/internal/auth"
)

// errUnauthorized — ошибка «требуется авторизация».
var errUnauthorized = errors.New("требуется авторизация")

// CORS оборачивает обработчик CORS-заголовками.
func CORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// requireAuth проверяет Bearer JWT и пропускает запрос только при валидном
// access-токене.
func requireAuth(a *auth.Service, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := bearerToken(r)
		if _, err := a.VerifyAccess(token); err != nil {
			SendError(w, http.StatusUnauthorized, errUnauthorized)
			return
		}
		next(w, r)
	}
}

// bearerToken достаёт JWT из заголовка Authorization: Bearer <token>.
func bearerToken(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if !strings.HasPrefix(h, "Bearer ") {
		return ""
	}
	return strings.TrimSpace(strings.TrimPrefix(h, "Bearer "))
}
