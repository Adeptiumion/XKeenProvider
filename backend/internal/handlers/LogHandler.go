package handlers

import (
	"net/http"

	"xkeen-provider/pkg/interfaces"
	"xkeen-provider/pkg/utils"
)

// LogHandler — отдача лога приложения в веб-морду.
type LogHandler struct {
	service interfaces.XKeenService
}

// NewLogHandler создаёт обработчик лога.
func NewLogHandler(service interfaces.XKeenService) *LogHandler {
	return &LogHandler{service: service}
}

// Read возвращает последние строки лога приложения.
func (h *LogHandler) Read() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !authorize(w, r, h.service) {
			return
		}
		utils.SendJSON(w, http.StatusOK, map[string]string{"log": utils.TailLog(0)})
	}
}
