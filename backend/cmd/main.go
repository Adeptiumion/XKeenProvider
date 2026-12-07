// Command xkeen-provider — веб-панель XK Provider для Keenetic + XKeen.
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"xkeen-provider/internal/components"
	"xkeen-provider/internal/handlers"
	"xkeen-provider/internal/middlewares"
	"xkeen-provider/internal/models"
	"xkeen-provider/internal/services"
	"xkeen-provider/pkg/utils"
)

// port — порт веб-интерфейса.
const port = "8090"

// main — точка входа: собирает приложение и запускает сервер.
func main() {
	if len(os.Args) > 1 && (os.Args[1] == "-version" || os.Args[1] == "--version") {
		fmt.Println("XK Provider " + models.AppVersion)
		return
	}

	application, service := App()

	server := &http.Server{
		Addr:    ":" + port,
		Handler: application,
	}
	StartServer(server, service)
}

// App собирает зависимости, регистрирует маршруты и возвращает http.Handler.
func App() (http.Handler, *services.XKeenServiceImpl) {
	base := utils.AppDir()

	// Сборка зависимостей (DI).
	authService, err := services.NewAuthService(base)
	if err != nil {
		utils.Error("не удалось инициализировать аутентификацию: " + err.Error())
		os.Exit(1)
	}

	versionDetector := services.NewXrayVersionDetectorService("")
	subConverter := components.NewSubscriptionConverter()
	vlessConverter := components.NewVlessConverter("")
	converter := services.NewConverterService(subConverter, vlessConverter, "")
	netStats := services.NewNetStatsService("")
	fetcher := components.NewHttpFetcher(30 * time.Second)
	xkeen := services.NewXKeenService(
		filepath.Join(base, "config.json"),
		filepath.Join(base, "subscription.json"),
		fetcher,
		subConverter,
		converter,
		netStats,
		versionDetector,
	)

	// Обработчики.
	authHandler := handlers.NewAuthHandler(authService)
	netStatHandler := handlers.NewNetStatHandler(xkeen)
	xkeenHandler := handlers.NewXKeenHandler(xkeen)
	logHandler := handlers.NewLogHandler()
	journalHandler := handlers.NewJournalHandler(xkeen)

	mux := http.NewServeMux()

	// Публичные маршруты.
	mux.HandleFunc("GET /api/version", authHandler.Version())
	mux.HandleFunc("GET /api/auth/status", authHandler.Status())
	mux.HandleFunc("POST /api/auth/setup", authHandler.Setup())
	mux.HandleFunc("POST /api/auth/login", authHandler.Login())
	mux.HandleFunc("POST /api/auth/refresh", authHandler.Refresh())

	// Защищённые маршруты (JWT).
	auth := middlewares.NewAuthMiddleware(authService)
	mux.Handle("GET /api/state", auth.Protect(netStatHandler.ReadState()))
	mux.Handle("POST /api/ping", auth.Protect(netStatHandler.Ping()))
	mux.Handle("POST /api/exitip", auth.Protect(netStatHandler.CheckExitIP()))
	mux.Handle("POST /api/config", auth.Protect(xkeenHandler.Configure()))
	mux.Handle("POST /api/source", auth.Protect(xkeenHandler.LoadSource()))
	mux.Handle("POST /api/refresh", auth.Protect(xkeenHandler.Refresh()))
	mux.Handle("POST /api/apply", auth.Protect(xkeenHandler.Apply()))
	mux.Handle("POST /api/auto", auth.Protect(xkeenHandler.SetAuto()))
	mux.Handle("POST /api/enable", auth.Protect(xkeenHandler.Enable()))
	mux.Handle("POST /api/disable", auth.Protect(xkeenHandler.Disable()))
	mux.Handle("POST /api/restart", auth.Protect(xkeenHandler.Restart()))
	mux.Handle("GET /api/log", auth.Protect(logHandler.Read()))
	mux.Handle("GET /api/journal/checks", auth.Protect(journalHandler.Checks()))
	mux.Handle("GET /api/journal/warmups", auth.Protect(journalHandler.Warmups()))

	// статика фронтенда.
	handlers.RegisterStatic(mux, filepath.Join(base, "frontend"))

	return middlewares.NewCorsMiddleware(mux), xkeen
}

// StartServer запускает сервер, фоновый прогрев и graceful shutdown.
func StartServer(server *http.Server, service *services.XKeenServiceImpl) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Ротация лога по числу строк.
	utils.StartLogRotation()

	// Фоновый прогрев и цикл авто-подбора.
	go service.Start(ctx)

	go func() {
		utils.Info("XK Provider " + models.AppVersion + ": http://0.0.0.0:" + port)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			utils.Error("ошибка сервера: " + err.Error())
			stop()
		}
	}()

	<-ctx.Done()
	utils.Info("остановка сервера…")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		utils.Error("ошибка graceful shutdown: " + err.Error())
	}
}
