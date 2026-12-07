package handlers

import (
	"net/http"

	"xkeen-provider/pkg/interfaces"
	"xkeen-provider/pkg/utils"
)

// JournalHandler — отдача журналов проверок и прогревов.
type JournalHandler struct {
	service interfaces.XKeenService
}

// NewJournalHandler создаёт обработчик журналов.
func NewJournalHandler(service interfaces.XKeenService) *JournalHandler {
	return &JournalHandler{service: service}
}

// Checks возвращает журнал проверок соединения.
func (h *JournalHandler) Checks() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		utils.SendJSON(w, http.StatusOK, map[string]any{"checks": h.service.Checks()})
	}
}

// Warmups возвращает журнал прогревов.
func (h *JournalHandler) Warmups() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		utils.SendJSON(w, http.StatusOK, map[string]any{"warmups": h.service.Warmups()})
	}
}
