package api

import (
	"net/http"

	"xkeen-provider/internal/auth"
	"xkeen-provider/internal/service"
	"xkeen-provider/internal/version"
	"xkeen-provider/pkg/logger"
)

// Handlers — HTTP-обработчики панели.
type Handlers struct {
	service service.Service
	auth    *auth.Service
}

// New создаёт обработчики с внедрёнными сервисом и аутентификацией.
func New(service service.Service, auth *auth.Service) *Handlers {
	return &Handlers{service: service, auth: auth}
}

// Register регистрирует все маршруты API.
func (h *Handlers) Register(mux *http.ServeMux) {
	// Публичные маршруты.
	mux.HandleFunc("GET /api/version", func(w http.ResponseWriter, _ *http.Request) {
		SendJSON(w, http.StatusOK, map[string]string{"version": version.App, "xray": version.Xray})
	})
	mux.HandleFunc("GET /api/auth/status", func(w http.ResponseWriter, _ *http.Request) {
		SendJSON(w, http.StatusOK, map[string]any{"configured": h.auth.Configured(), "version": version.App})
	})
	mux.HandleFunc("POST /api/auth/setup", h.setupAuth)
	mux.HandleFunc("POST /api/auth/login", h.login)
	mux.HandleFunc("POST /api/auth/refresh", h.refresh)

	// Защищённые маршруты (JWT).
	mux.HandleFunc("GET /api/state", h.authn(h.readState))
	mux.HandleFunc("POST /api/ping", h.authn(h.ping))
	mux.HandleFunc("POST /api/exitip", h.authn(h.checkExitIP))
	mux.HandleFunc("POST /api/config", h.authn(h.configure))
	mux.HandleFunc("POST /api/source", h.authn(h.loadSource))
	mux.HandleFunc("POST /api/refresh", h.authn(h.refreshNodes))
	mux.HandleFunc("POST /api/apply", h.authn(h.apply))
	mux.HandleFunc("POST /api/auto", h.authn(h.setAuto))
	mux.HandleFunc("POST /api/enable", h.authn(h.enable))
	mux.HandleFunc("POST /api/disable", h.authn(h.disable))
	mux.HandleFunc("POST /api/restart", h.authn(h.restart))
	mux.HandleFunc("GET /api/log", h.authn(h.log))
	mux.HandleFunc("GET /api/journal/checks", h.authn(h.checks))
	mux.HandleFunc("GET /api/journal/warmups", h.authn(h.warmups))
}

// authn оборачивает защищённый обработчик проверкой JWT.
func (h *Handlers) authn(next http.HandlerFunc) http.HandlerFunc {
	return requireAuth(h.auth, next)
}

// ------------------------- аутентификация -------------------------------

func (h *Handlers) setupAuth(w http.ResponseWriter, r *http.Request) {
	body := readBody(r)
	tokens, err := h.auth.Setup(stringField(body, "username"), stringField(body, "password"))
	if err != nil {
		SendError(w, http.StatusBadRequest, err)
		return
	}
	SendJSON(w, http.StatusOK, tokens)
}

func (h *Handlers) login(w http.ResponseWriter, r *http.Request) {
	body := readBody(r)
	tokens, err := h.auth.Login(stringField(body, "username"), stringField(body, "password"))
	if err != nil {
		SendError(w, http.StatusUnauthorized, err)
		return
	}
	SendJSON(w, http.StatusOK, tokens)
}

func (h *Handlers) refresh(w http.ResponseWriter, r *http.Request) {
	body := readBody(r)
	tokens, err := h.auth.Refresh(stringField(body, "refresh"))
	if err != nil {
		SendError(w, http.StatusUnauthorized, err)
		return
	}
	SendJSON(w, http.StatusOK, tokens)
}

// ------------------------- состояние и измерения ------------------------

func (h *Handlers) readState(w http.ResponseWriter, r *http.Request) {
	state, err := h.service.State()
	if err != nil {
		SendError(w, http.StatusBadRequest, err)
		return
	}
	SendJSON(w, http.StatusOK, state)
}

func (h *Handlers) ping(w http.ResponseWriter, r *http.Request) {
	if err := h.service.Ping(); err != nil {
		SendError(w, http.StatusBadRequest, err)
		return
	}
	SendOK(w)
}

func (h *Handlers) checkExitIP(w http.ResponseWriter, r *http.Request) {
	body := readBody(r)
	if err := h.service.CheckExitIP(intField(body, "index")); err != nil {
		SendError(w, http.StatusBadRequest, err)
		return
	}
	SendOK(w)
}

// ------------------------- управление -----------------------------------

func (h *Handlers) configure(w http.ResponseWriter, r *http.Request) {
	body := readBody(r)
	if err := h.service.Configure(stringField(body, "path")); err != nil {
		SendError(w, http.StatusBadRequest, err)
		return
	}
	SendOK(w)
}

func (h *Handlers) loadSource(w http.ResponseWriter, r *http.Request) {
	body := readBody(r)
	if err := h.service.LoadSource(stringField(body, "value")); err != nil {
		SendError(w, http.StatusBadRequest, err)
		return
	}
	SendOK(w)
}

func (h *Handlers) refreshNodes(w http.ResponseWriter, _ *http.Request) {
	if err := h.service.Refresh(); err != nil {
		SendError(w, http.StatusBadRequest, err)
		return
	}
	SendOK(w)
}

func (h *Handlers) apply(w http.ResponseWriter, r *http.Request) {
	body := readBody(r)
	if err := h.service.Apply(intField(body, "index")); err != nil {
		SendError(w, http.StatusBadRequest, err)
		return
	}
	SendOK(w)
}

func (h *Handlers) setAuto(w http.ResponseWriter, r *http.Request) {
	body := readBody(r)
	if err := h.service.SetAuto(boolField(body, "enabled"), intField(body, "interval")); err != nil {
		SendError(w, http.StatusBadRequest, err)
		return
	}
	SendOK(w)
}

func (h *Handlers) enable(w http.ResponseWriter, _ *http.Request) {
	if err := h.service.Enable(); err != nil {
		SendError(w, http.StatusBadRequest, err)
		return
	}
	SendOK(w)
}

func (h *Handlers) disable(w http.ResponseWriter, _ *http.Request) {
	if err := h.service.Disable(); err != nil {
		SendError(w, http.StatusBadRequest, err)
		return
	}
	SendOK(w)
}

func (h *Handlers) restart(w http.ResponseWriter, _ *http.Request) {
	if err := h.service.Restart(); err != nil {
		SendError(w, http.StatusBadRequest, err)
		return
	}
	SendOK(w)
}

// ------------------------- лог и журналы --------------------------------

func (h *Handlers) log(w http.ResponseWriter, _ *http.Request) {
	SendJSON(w, http.StatusOK, map[string]string{"log": logger.TailLog(0)})
}

func (h *Handlers) checks(w http.ResponseWriter, _ *http.Request) {
	SendJSON(w, http.StatusOK, map[string]any{"checks": h.service.Checks()})
}

func (h *Handlers) warmups(w http.ResponseWriter, _ *http.Request) {
	SendJSON(w, http.StatusOK, map[string]any{"warmups": h.service.Warmups()})
}
