package handlers

import (
	"net/http"

	"xkeen-provider/internal/handlers/helpers"
	"xkeen-provider/pkg/interfaces"
	"xkeen-provider/pkg/utils"
)

// NetStatHandler — ручки для определения пинга, реального адреса и состояния.
type NetStatHandler struct {
	service interfaces.XKeenService
}

// NewNetStatHandler создаёт обработчик net-stat маршрутов.
func NewNetStatHandler(service interfaces.XKeenService) *NetStatHandler {
	return &NetStatHandler{service: service}
}

// Version отдаёт версию приложения и поддерживаемую версию Xray (публичный).
func (h *NetStatHandler) Version() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		app, xray := h.service.Version()
		utils.SendJSON(w, http.StatusOK, map[string]string{"version": app, "xray": xray})
	}
}

// ReadState отдаёт состояние панели.
func (h *NetStatHandler) ReadState() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		state, err := h.service.State(r.Context())
		if err != nil {
			utils.SendError(w, http.StatusBadRequest, err)
			return
		}
		utils.SendJSON(w, http.StatusOK, state)
	}
}

// Progress отдаёт текущий процент выполнения (0-100) и подпись этапа.
func (h *NetStatHandler) Progress() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, stage := h.service.Progress()
		utils.SendJSON(w, http.StatusOK, map[string]any{"progress": p, "stage": stage})
	}
}

// Ping измеряет TCP-пинг и реальные адреса всех узлов.
func (h *NetStatHandler) Ping() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := h.service.Ping(r.Context()); err != nil {
			utils.SendError(w, http.StatusBadRequest, err)
			return
		}
		utils.SendOK(w)
	}
}

// CheckExitIP проверяет узел реальным микроподключением.
func (h *NetStatHandler) CheckExitIP() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body := helpers.ReadBody(r)
		if err := h.service.CheckExitIP(r.Context(), helpers.IntField(body, "index")); err != nil {
			utils.SendError(w, http.StatusBadRequest, err)
			return
		}
		utils.SendOK(w)
	}
}
