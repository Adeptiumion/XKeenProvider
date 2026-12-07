package handlers

import (
	"net/http"

	"xkeen-provider/pkg/utils"
)

// LogHandler — отдача лога приложения в веб-морду.
type LogHandler struct{}

// NewLogHandler создаёт обработчик лога.
func NewLogHandler() *LogHandler {
	return &LogHandler{}
}

// Read возвращает последние строки лога приложения.
func (h *LogHandler) Read() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		utils.SendJSON(w, http.StatusOK, map[string]string{"log": utils.TailLog(0)})
	}
}
