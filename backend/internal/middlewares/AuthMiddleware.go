package middlewares

import (
	"errors"
	"net/http"
	"strings"

	"xkeen-provider/pkg/interfaces"
	"xkeen-provider/pkg/utils"
)

// errUnauthorized — ошибка «требуется авторизация».
var errUnauthorized = errors.New("требуется авторизация")

// AuthMiddleware — проверка JWT access-токена перед допуском к защищённым
// маршрутам.
type AuthMiddleware struct {
	auth interfaces.AuthService
}

// NewAuthMiddleware создаёт middleware авторизации.
func NewAuthMiddleware(auth interfaces.AuthService) *AuthMiddleware {
	return &AuthMiddleware{auth: auth}
}

// Protect оборачивает обработчик проверкой Bearer JWT.
func (m *AuthMiddleware) Protect(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, err := m.auth.VerifyAccess(r.Context(), bearerToken(r)); err != nil {
			utils.SendError(w, http.StatusUnauthorized, errUnauthorized)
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
