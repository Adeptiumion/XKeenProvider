package utils

import (
	"bufio"
	"io"
	"os"
	"strings"
	"time"
)

// DefaultLogPath — путь к файлу лога по умолчанию (совпадает с auto.sh).
const DefaultLogPath = "/opt/var/log/xkprovider.log"

// MaxLogLines — порог числа строк, после которого лог очищается.
const MaxLogLines = 3000

// LogPath возвращает путь к файлу лога (XKPROVIDER_LOG или значение по умолчанию).
func LogPath() string {
	if p := os.Getenv("XKPROVIDER_LOG"); p != "" {
		return p
	}
	return DefaultLogPath
}

// StartLogRotation запускает фоновую очистку лога при превышении MaxLogLines.
func StartLogRotation() {
	go func() {
		for {
			time.Sleep(60 * time.Second)
			RotateLogIfNeeded()
		}
	}()
}

// RotateLogIfNeeded очищает лог, если число строк превысило MaxLogLines.
func RotateLogIfNeeded() {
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
