package handlers

import (
	"net/http"

	"xkeen-provider/pkg/interfaces"
	"xkeen-provider/pkg/utils"
)

// XKeenHandler — ручки XKeen от одноимённого сервиса.
type XKeenHandler struct {
	service interfaces.XKeenService
}

// NewXKeenHandler создаёт обработчик XKeen-маршрутов.
func NewXKeenHandler(service interfaces.XKeenService) *XKeenHandler {
	return &XKeenHandler{service: service}
}

// AuthStatus сообщает, настроены ли учётные данные (публичный).
func (h *XKeenHandler) AuthStatus() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		utils.SendJSON(w, http.StatusOK, map[string]bool{"configured": h.service.AuthStatus(r.Context())})
	}
}

// SetupAuth создаёт логин/пароль (публичный, однократный).
func (h *XKeenHandler) SetupAuth() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body := readBody(r)
		if err := h.service.ConfigureAuth(r.Context(), stringField(body, "username"), stringField(body, "password")); err != nil {
			utils.SendError(w, http.StatusBadRequest, err)
			return
		}
		utils.SendOK(w)
	}
}

// Configure задаёт путь к каталогу конфигов Xray.
func (h *XKeenHandler) Configure() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !authorize(w, r, h.service) {
			return
		}
		body := readBody(r)
		if err := h.service.Configure(r.Context(), stringField(body, "path")); err != nil {
			utils.SendError(w, http.StatusBadRequest, err)
			return
		}
		utils.SendOK(w)
	}
}

// LoadSource принимает URL подписки или vless/trojan-ссылку.
func (h *XKeenHandler) LoadSource() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !authorize(w, r, h.service) {
			return
		}
		body := readBody(r)
		if err := h.service.LoadSource(r.Context(), stringField(body, "value")); err != nil {
			utils.SendError(w, http.StatusBadRequest, err)
			return
		}
		utils.SendOK(w)
	}
}

// Refresh перечитывает подписку и обновляет узлы.
func (h *XKeenHandler) Refresh() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !authorize(w, r, h.service) {
			return
		}
		if err := h.service.Refresh(r.Context()); err != nil {
			utils.SendError(w, http.StatusBadRequest, err)
			return
		}
		utils.SendOK(w)
	}
}

// Apply применяет узел по индексу.
func (h *XKeenHandler) Apply() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !authorize(w, r, h.service) {
			return
		}
		body := readBody(r)
		if err := h.service.Apply(r.Context(), intField(body, "index")); err != nil {
			utils.SendError(w, http.StatusBadRequest, err)
			return
		}
		utils.SendOK(w)
	}
}

// SetAuto включает/выключает авто-подбор.
func (h *XKeenHandler) SetAuto() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !authorize(w, r, h.service) {
			return
		}
		body := readBody(r)
		if err := h.service.SetAuto(r.Context(), boolField(body, "enabled"), intField(body, "interval")); err != nil {
			utils.SendError(w, http.StatusBadRequest, err)
			return
		}
		utils.SendOK(w)
	}
}

// Enable включает прокси.
func (h *XKeenHandler) Enable() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !authorize(w, r, h.service) {
			return
		}
		if err := h.service.Enable(r.Context()); err != nil {
			utils.SendError(w, http.StatusBadRequest, err)
			return
		}
		utils.SendOK(w)
	}
}

// Disable выключает прокси.
func (h *XKeenHandler) Disable() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !authorize(w, r, h.service) {
			return
		}
		if err := h.service.Disable(r.Context()); err != nil {
			utils.SendError(w, http.StatusBadRequest, err)
			return
		}
		utils.SendOK(w)
	}
}

// Restart перезапускает xkeen.
func (h *XKeenHandler) Restart() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !authorize(w, r, h.service) {
			return
		}
		if err := h.service.Restart(r.Context()); err != nil {
			utils.SendError(w, http.StatusBadRequest, err)
			return
		}
		utils.SendOK(w)
	}
}
