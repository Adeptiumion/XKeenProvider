package utils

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
