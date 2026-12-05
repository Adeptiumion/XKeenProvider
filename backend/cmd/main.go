// Command xkeen-provider — веб-панель XK Provider для Keenetic + XKeen.
package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"xkeen-provider/internal/components"
	"xkeen-provider/internal/handlers"
	"xkeen-provider/internal/middlewares"
	"xkeen-provider/internal/services"
	"xkeen-provider/pkg/utils"
)

// port — порт веб-интерфейса.
const port = "8090"

// main — точка входа: собирает приложение и запускает сервер.
func main() {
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
	versionDetector := services.NewXrayVersionDetectorService("")
	subConverter := components.NewSubscriptionConverter()
	converter := services.NewConverterService(versionDetector, subConverter, "")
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
	netStatHandler := handlers.NewNetStatHandler(xkeen)
	xkeenHandler := handlers.NewXKeenHandler(xkeen)
	logHandler := handlers.NewLogHandler(xkeen)

	mux := http.NewServeMux()

	// net-stat: пинг и реальные адреса.
	mux.Handle("GET /api/state", netStatHandler.ReadState())   // состояние панели
	mux.Handle("POST /api/ping", netStatHandler.Ping())        // TCP-пинг всех узлов
	mux.Handle("POST /api/exitip", netStatHandler.CheckExitIP()) // микроподключение узла

	// xkeen: управление подпиской, прокси и конфигом.
	mux.Handle("GET /api/auth/status", xkeenHandler.AuthStatus()) // настроены ли учётные данные
	mux.Handle("POST /api/auth/setup", xkeenHandler.SetupAuth())  // создать логин/пароль
	mux.Handle("POST /api/config", xkeenHandler.Configure())      // путь к конфигам Xray
	mux.Handle("POST /api/source", xkeenHandler.LoadSource())     // URL подписки / ссылка
	mux.Handle("POST /api/refresh", xkeenHandler.Refresh())       // обновить подписку + прогрев
	mux.Handle("POST /api/apply", xkeenHandler.Apply())           // применить узел
	mux.Handle("POST /api/auto", xkeenHandler.SetAuto())          // авто-подбор
	mux.Handle("POST /api/enable", xkeenHandler.Enable())         // включить прокси
	mux.Handle("POST /api/disable", xkeenHandler.Disable())       // выключить прокси
	mux.Handle("POST /api/restart", xkeenHandler.Restart())       // перезапустить xkeen
	mux.Handle("GET /api/log", logHandler.Read())                  // лог приложения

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
		utils.Info("XK Provider: http://0.0.0.0:" + port)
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
