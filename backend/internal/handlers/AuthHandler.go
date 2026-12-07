package handlers

import (
	"net/http"

	"xkeen-provider/internal/models"
	"xkeen-provider/pkg/interfaces"
	"xkeen-provider/pkg/utils"
)

// AuthHandler — ручки аутентификации (JWT).
type AuthHandler struct {
	service interfaces.AuthService
}

// NewAuthHandler создаёт обработчик маршрутов аутентификации.
func NewAuthHandler(service interfaces.AuthService) *AuthHandler {
	return &AuthHandler{service: service}
}

// Version отдаёт версию приложения и поддерживаемую версию Xray (публичный).
func (h *AuthHandler) Version() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		utils.SendJSON(w, http.StatusOK, map[string]string{
			"version": models.AppVersion,
			"xray":    models.SupportedXray,
		})
	}
}

// Status сообщает, настроены ли учётные данные (публичный).
func (h *AuthHandler) Status() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		utils.SendJSON(w, http.StatusOK, map[string]any{
			"configured": h.service.Configured(),
			"version":    models.AppVersion,
		})
	}
}

// Setup создаёт пользователя (публичный, однократный) и возвращает токены.
func (h *AuthHandler) Setup() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body := readBody(r)
		tokens, err := h.service.Setup(r.Context(), stringField(body, "username"), stringField(body, "password"))
		if err != nil {
			utils.SendError(w, http.StatusBadRequest, err)
			return
		}
		utils.SendJSON(w, http.StatusOK, tokens)
	}
}

// Login проверяет учётные данные и возвращает токены.
func (h *AuthHandler) Login() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body := readBody(r)
		tokens, err := h.service.Login(r.Context(), stringField(body, "username"), stringField(body, "password"))
		if err != nil {
			utils.SendError(w, http.StatusUnauthorized, err)
			return
		}
		utils.SendJSON(w, http.StatusOK, tokens)
	}
}

// Refresh обновляет пару токенов по refresh-токену.
func (h *AuthHandler) Refresh() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body := readBody(r)
		tokens, err := h.service.Refresh(r.Context(), stringField(body, "refresh"))
		if err != nil {
			utils.SendError(w, http.StatusUnauthorized, err)
			return
		}
		utils.SendJSON(w, http.StatusOK, tokens)
	}
}
