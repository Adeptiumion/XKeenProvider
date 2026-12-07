// Command xkprovider — веб-панель XK Provider для Keenetic + XKeen.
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

	"xkeen-provider/internal/api"
	"xkeen-provider/internal/auth"
	"xkeen-provider/internal/netstat"
	"xkeen-provider/internal/service"
	"xkeen-provider/internal/store"
	"xkeen-provider/internal/version"
	"xkeen-provider/internal/xray"
	"xkeen-provider/pkg/logger"
)

// port — порт веб-интерфейса.
const port = "8090"

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "-version" || os.Args[1] == "--version") {
		fmt.Println("XK Provider " + version.App)
		return
	}

	app, svc := App()
	server := &http.Server{Addr: ":" + port, Handler: app}
	StartServer(server, svc)
}

// App собирает зависимости, регистрирует маршруты и возвращает http.Handler
// и сервис для запуска фоновых задач.
func App() (http.Handler, *service.XKeen) {
	base := appDir()

	authSvc, err := auth.New(base)
	if err != nil {
		logger.Error("не удалось инициализировать аутентификацию: " + err.Error())
		os.Exit(1)
	}

	st := store.New(base)
	net := netstat.New(xray.Bin())
	svc := service.New(st, net, nil)

	h := api.New(svc, authSvc)
	mux := http.NewServeMux()
	h.Register(mux)
	api.RegisterStatic(mux, filepath.Join(base, "frontend"))

	return api.CORS(mux), svc
}

// StartServer запускает сервер, фоновый прогрев и graceful shutdown.
func StartServer(server *http.Server, svc *service.XKeen) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger.StartRotation()

	// Фоновый прогрев и цикл авто-подбора.
	go svc.Start(ctx)

	go func() {
		logger.Info("XK Provider " + version.App + ": http://0.0.0.0:" + port)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("ошибка сервера: " + err.Error())
			stop()
		}
	}()

	<-ctx.Done()
	logger.Info("остановка сервера…")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Error("ошибка graceful shutdown: " + err.Error())
	}
}

// appDir возвращает каталог приложения: XKPROVIDER_HOME или рабочий каталог.
func appDir() string {
	if home := os.Getenv("XKPROVIDER_HOME"); home != "" {
		return home
	}
	wd, err := os.Getwd()
	if err != nil {
		return "."
	}
	return wd
}
