// Package logger предоставляет единый zap-логгер приложения: цветной вывод
// в консоль и запись в файл для веб-морды, плюс ротацию и чтение хвоста.
package logger

import (
	"bufio"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// DefaultLogPath — путь к файлу лога по умолчанию (совпадает с auto.sh).
const DefaultLogPath = "/opt/var/log/xkprovider.log"

// MaxLogLines — порог числа строк, после которого лог очищается.
const MaxLogLines = 3000

// log — единственный глобальный экземпляр логгера.
var log *zap.Logger

func init() {
	log = buildLogger()
}

// buildLogger собирает логгер zap: цветные уровни, вывод в stdout и файл.
func buildLogger() *zap.Logger {
	cfg := zap.NewDevelopmentConfig()
	cfg.EncoderConfig.EncodeLevel = zapcore.CapitalColorLevelEncoder
	core := zapcore.NewCore(
		zapcore.NewConsoleEncoder(cfg.EncoderConfig),
		zapcore.NewMultiWriteSyncer(zapcore.AddSync(os.Stdout), newFileSink(LogPath())),
		cfg.Level,
	)
	return zap.New(core, zap.AddCallerSkip(1))
}

// fileSink — пишет в файл лога, создавая каталог на лету.
type fileSink struct {
	path string
	mu   sync.Mutex
}

func newFileSink(path string) *fileSink { return &fileSink{path: path} }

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

// Debug логирует сообщение уровня Debug.
func Debug(msg string) { log.Debug(msg) }

// Info логирует сообщение уровня Info.
func Info(msg string) { log.Info(msg) }

// Warn логирует сообщение уровня Warn (со стектрейсом).
func Warn(msg string) { log.Warn(msg) }

// Error логирует сообщение уровня Error (со стектрейсом).
func Error(msg string) { log.Error(msg) }

// Sync сбрасывает буферы логгера.
func Sync() { _ = log.Sync() }

// LogPath возвращает путь к файлу лога (XKPROVIDER_LOG или значение по умолчанию).
func LogPath() string {
	if p := os.Getenv("XKPROVIDER_LOG"); p != "" {
		return p
	}
	return DefaultLogPath
}

// StartRotation запускает фоновую очистку лога при превышении MaxLogLines.
func StartRotation() {
	go func() {
		for {
			time.Sleep(60 * time.Second)
			RotateIfNeeded()
		}
	}()
}

// RotateIfNeeded очищает лог, если число строк превысило MaxLogLines.
func RotateIfNeeded() {
	lines, err := countLines(LogPath())
	if err != nil || lines <= MaxLogLines {
		return
	}
	_ = os.Truncate(LogPath(), 0)
}

// TailLog читает последние lines строк файла лога (по умолчанию 500).
func TailLog(lines int) string {
	if lines <= 0 {
		lines = 500
	}
	const maxBytes = 256 * 1024
	f, err := os.Open(LogPath())
	if err != nil {
		return ""
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return ""
	}
	offset := info.Size() - maxBytes
	if offset < 0 {
		offset = 0
	}
	_, _ = f.Seek(offset, 0)
	data, _ := io.ReadAll(f)
	all := strings.Split(string(data), "\n")
	if len(all) > lines {
		all = all[len(all)-lines:]
	}
	return strings.Join(all, "\n")
}

// countLines считает число строк в файле.
func countLines(path string) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	buf := make([]byte, 0, 64*1024)
	sc.Buffer(buf, 1024*1024)
	n := 0
	for sc.Scan() {
		n++
	}
	return n, sc.Err()
}
