// Package api содержит HTTP-обработчики, middleware авторизации и раздачу
// статики фронтенда.
package api

import (
	"encoding/json"
	"net/http"
)

// SendJSON записывает JSON-ответ с заданным статусом.
func SendJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

// SendOK записывает успешный ответ {"ok": true}.
func SendOK(w http.ResponseWriter) {
	SendJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// SendError записывает JSON-ошибку {"err_msg": "..."}.
func SendError(w http.ResponseWriter, status int, err error) {
	SendJSON(w, status, map[string]string{"err_msg": err.Error()})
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
