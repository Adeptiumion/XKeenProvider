// Package helpers — вспомогательные функции HTTP-обработчиков.
package helpers

import (
	"encoding/json"
	"net/http"
)

// ReadBody читает JSON-тело запроса в map.
func ReadBody(r *http.Request) map[string]any {
	defer r.Body.Close()
	body := map[string]any{}
	_ = json.NewDecoder(r.Body).Decode(&body)
	return body
}

// StringField возвращает строковое поле из тела запроса.
func StringField(body map[string]any, key string) string {
	if s, ok := body[key].(string); ok {
		return s
	}
	return ""
}

// IntField возвращает целочисленное поле из тела запроса.
func IntField(body map[string]any, key string) int {
	switch v := body[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	default:
		return 0
	}
}

// BoolField возвращает булево поле из тела запроса.
func BoolField(body map[string]any, key string) bool {
	b, _ := body[key].(bool)
	return b
}
