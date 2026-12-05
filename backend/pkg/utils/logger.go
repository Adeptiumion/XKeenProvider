// Package utils содержит утилиты приложения.
package utils

import (
	"os"
	"path/filepath"
	"sync"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// log — единственный глобальный экземпляр логгера приложения. zap.Logger
// потокобезопасен, поэтому его можно безопасно использовать из
// произвольного числа горутин одновременно.
var log *zap.Logger

func init() {
	log = buildLogger()
}

// Цвета текста сообщения в логах.
const (
	// msgColor — нейтральный белый цвет для текста сообщения.
	msgColor = "\x1b[37m"
	// colorReset — сброс оформления.
	colorReset = "\x1b[0m"
)

// buildLogger собирает development-логгер zap с цветной раскраской уровней,
// временем в формате ISO-8601 и автоматическими стектрейсами для сообщений
// уровня Warn и выше.
func buildLogger() *zap.Logger {
	cfg := zap.NewDevelopmentConfig()
	// Ключевое слово уровня окрашивается по уровню; текст сообщения
	// окрашивается в нейтральный белый цвет в функциях-обёртках ниже.
	cfg.EncoderConfig.EncodeLevel = zapcore.CapitalColorLevelEncoder

	// Пишем и в консоль (stdout), и напрямую в файл лога (для веб-морды).
	core := zapcore.NewCore(
		zapcore.NewConsoleEncoder(cfg.EncoderConfig),
		zapcore.NewMultiWriteSyncer(zapcore.AddSync(os.Stdout), newFileSink(LogPath())),
		cfg.Level,
	)
	return zap.New(core, zap.AddCallerSkip(1))
}

// fileSink — WriteSyncer, пишущий в файл лога. Каталог создаётся на лету,
// ошибки открытия игнорируются (в dev-окружении лог в файл не обязателен).
type fileSink struct {
	path string
	mu   sync.Mutex
}

func newFileSink(path string) *fileSink {
	return &fileSink{path: path}
}

func (s *fileSink) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return len(p), nil
	}
	f, err := os.OpenFile(s.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return len(p), nil
	}
	defer f.Close()
	_, _ = f.Write(p)
	return len(p), nil
}

func (s *fileSink) Sync() error { return nil }

// Logger возвращает глобальный экземпляр логгера.
func Logger() *zap.Logger {
	return log
}

// colorize оборачивает сообщение в нейтральный белый цвет.
func colorize(msg string) string {
	return msgColor + msg + colorReset
}

// Debug логирует сообщение на уровне Debug с дополнительными полями fields.
func Debug(msg string, fields ...zap.Field) {
	log.Debug(colorize(msg), fields...)
}

// Info логирует сообщение на уровне Info с дополнительными полями fields.
func Info(msg string, fields ...zap.Field) {
	log.Info(colorize(msg), fields...)
}

// Warn логирует сообщение на уровне Warn с дополнительными полями fields.
// Сообщения уровня Warn и выше автоматически дополняются стектрейсом.
func Warn(msg string, fields ...zap.Field) {
	log.Warn(colorize(msg), fields...)
}

// Error логирует сообщение на уровне Error с дополнительными полями fields.
// Сообщения уровня Error и выше автоматически дополняются стектрейсом.
func Error(msg string, fields ...zap.Field) {
	log.Error(colorize(msg), fields...)
}

// Fatal логирует сообщение на уровне Fatal и завершает процесс с кодом 1.
func Fatal(msg string, fields ...zap.Field) {
	log.Fatal(colorize(msg), fields...)
}

// Sync сбрасывает буферы логгера. Возвращаемую ошибку можно безопасно
// игнорировать для логгеров, пишущих в stdout.
func Sync() {
	_ = log.Sync()
}
