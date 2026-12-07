package services

import (
	"context"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"xkeen-provider/internal/models"
)

// runCommand выполняет внешнюю команду с окружением Entware и возвращает вывод.
func runCommand(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = entwareEnv()
	return cmd.CombinedOutput()
}

// entwareEnv возвращает окружение с PATH, включающим каталоги Entware.
func entwareEnv() []string {
	const path = "PATH=/opt/sbin:/opt/bin:/usr/sbin:/usr/bin:/sbin:/bin"
	env := os.Environ()
	for i, e := range env {
		if strings.HasPrefix(e, "PATH=") {
			env[i] = path
			return env
		}
	}
	return append(env, path)
}

// findXray ищет бинарь Xray в PATH и стандартных путях Entware.
func findXray() string {
	if p, err := exec.LookPath("xray"); err == nil {
		return p
	}
	for _, p := range []string{"/opt/sbin/xray", "/opt/bin/xray"} {
		if fileExists(p) {
			return p
		}
	}
	return "/opt/sbin/xray"
}

// findXkeen ищет бинарь xkeen в PATH и стандартном пути Entware.
func findXkeen() string {
	if p, err := exec.LookPath("xkeen"); err == nil {
		return p
	}
	return "/opt/sbin/xkeen"
}

// fileExists сообщает, существует ли файл по пути.
func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// isIP сообщает, является ли строка IP-литералом.
func isIP(value string) bool {
	return net.ParseIP(value) != nil
}

// isHTTPURL сообщает, является ли строка http(s)-URL.
func isHTTPURL(value string) bool {
	return strings.HasPrefix(value, "http://") || strings.HasPrefix(value, "https://")
}

// intPtr возвращает указатель на int (для nil-полей JSON).
func intPtr(v int) *int {
	return &v
}

// itoa — строковое представление int.
func itoa(v int) string {
	return strconv.Itoa(v)
}

// intPtrVal возвращает значение int из указателя (0 для nil).
func intPtrVal(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

// indexByKey находит индекс узла по ключу; -1, если не найден.
func indexByKey(nodes []models.Node, key string) int {
	for i := range nodes {
		if nodes[i].Key == key {
			return i
		}
	}
	return -1
}

// errString возвращает текст ошибки или пустую строку для nil.
func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
