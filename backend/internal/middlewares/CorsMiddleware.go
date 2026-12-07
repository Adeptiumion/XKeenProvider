// Package middlewares содержит HTTP-middleware приложения.
package middlewares

import "net/http"

// CorsMiddleware добавляет CORS-заголовки для фронтенда.
type CorsMiddleware struct {
	next http.Handler
}

// NewCorsMiddleware создаёт CORS-middleware поверх следующего обработчика.
func NewCorsMiddleware(next http.Handler) *CorsMiddleware {
	return &CorsMiddleware{next: next}
}

// ServeHTTP оборачивает следующий обработчик CORS-заголовками.
func (m *CorsMiddleware) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	m.next.ServeHTTP(w, r)
}
