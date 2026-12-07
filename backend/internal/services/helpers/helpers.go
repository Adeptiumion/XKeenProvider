// Package helpers — вспомогательные функции сервисов.
package helpers

import (
	"context"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"xkeen-provider/internal/models"
)

// RunCommand выполняет внешнюю команду с окружением Entware и возвращает вывод.
func RunCommand(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = EntwareEnv()
	return cmd.CombinedOutput()
}

// EntwareEnv возвращает окружение с PATH, включающим каталоги Entware.
func EntwareEnv() []string {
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

// FindXray ищет бинарь Xray в PATH и стандартных путях Entware.
func FindXray() string {
	if p, err := exec.LookPath("xray"); err == nil {
		return p
	}
	for _, p := range []string{"/opt/sbin/xray", "/opt/bin/xray"} {
		if FileExists(p) {
			return p
		}
	}
	return "/opt/sbin/xray"
}

// FindXkeen ищет бинарь xkeen в PATH и стандартном пути Entware.
func FindXkeen() string {
	if p, err := exec.LookPath("xkeen"); err == nil {
		return p
	}
	return "/opt/sbin/xkeen"
}

// FileExists сообщает, существует ли файл по пути.
func FileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// IsIP сообщает, является ли строка IP-литералом.
func IsIP(value string) bool {
	return net.ParseIP(value) != nil
}

// IsHTTPURL сообщает, является ли строка http(s)-URL.
func IsHTTPURL(value string) bool {
	return strings.HasPrefix(value, "http://") || strings.HasPrefix(value, "https://")
}

// IntPtr возвращает указатель на int (для nil-полей JSON).
func IntPtr(v int) *int {
	return &v
}

// Itoa — строковое представление int.
func Itoa(v int) string {
	return strconv.Itoa(v)
}

// IntPtrVal возвращает значение int из указателя (0 для nil).
func IntPtrVal(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

// IndexByKey находит индекс узла по ключу; -1, если не найден.
func IndexByKey(nodes []models.Node, key string) int {
	for i := range nodes {
		if nodes[i].Key == key {
			return i
		}
	}
	return -1
}

// ErrString возвращает текст ошибки или пустую строку для nil.
func ErrString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
