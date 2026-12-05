package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	"xkeen-provider/pkg/interfaces"
	"xkeen-provider/pkg/utils"
)

// errUnauthorized — ошибка «требуется авторизация».
var errUnauthorized = errors.New("требуется авторизация")

// authorize проверяет Basic-авторизацию; true — доступ разрешён.
func authorize(w http.ResponseWriter, r *http.Request, svc interfaces.XKeenService) bool {
	if !svc.AuthStatus(r.Context()) {
		return true // учётные данные ещё не заданы
	}
	username, password, ok := r.BasicAuth()
	if ok && svc.CheckCredentials(r.Context(), username, password) {
		return true
	}
	utils.SendError(w, http.StatusUnauthorized, errUnauthorized)
	return false
}

// readBody читает JSON-тело запроса в map.
func readBody(r *http.Request) map[string]any {
	defer r.Body.Close()
	body := map[string]any{}
	_ = json.NewDecoder(r.Body).Decode(&body)
	return body
}

// stringField возвращает строковое поле из тела запроса.
func stringField(body map[string]any, key string) string {
	if s, ok := body[key].(string); ok {
		return s
	}
	return ""
}

// intField возвращает целочисленное поле из тела запроса.
func intField(body map[string]any, key string) int {
	switch v := body[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	default:
		return 0
	}
}

// boolField возвращает булево поле из тела запроса.
func boolField(body map[string]any, key string) bool {
	b, _ := body[key].(bool)
	return b
}
