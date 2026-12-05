package handlers

import (
	"net/http"

	"xkeen-provider/pkg/interfaces"
	"xkeen-provider/pkg/utils"
)

// NetStatHandler — ручки для определения пинга и реального адреса до сервера.
type NetStatHandler struct {
	service interfaces.XKeenService
}

// NewNetStatHandler создаёт обработчик net-stat маршрутов.
func NewNetStatHandler(service interfaces.XKeenService) *NetStatHandler {
	return &NetStatHandler{service: service}
}

// ReadState отдаёт состояние панели.
func (h *NetStatHandler) ReadState() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !authorize(w, r, h.service) {
			return
		}
		state, err := h.service.State(r.Context())
		if err != nil {
			utils.SendError(w, http.StatusBadRequest, err)
			return
		}
		utils.SendJSON(w, http.StatusOK, state)
	}
}

// Ping измеряет TCP-пинг и реальные адреса всех узлов.
func (h *NetStatHandler) Ping() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !authorize(w, r, h.service) {
			return
		}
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
		if !authorize(w, r, h.service) {
			return
		}
		body := readBody(r)
		if err := h.service.CheckExitIP(r.Context(), intField(body, "index")); err != nil {
			utils.SendError(w, http.StatusBadRequest, err)
			return
		}
		utils.SendOK(w)
	}
}
