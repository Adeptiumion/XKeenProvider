// Package xray инкапсулирует работу с бинарниками Xray/XKeen: поиск путей,
// выполнение команд с окружением Entware, определение версии и запись
// 04_outbounds.json.
package xray

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"xkeen-provider/internal/model"
	"xkeen-provider/internal/version"
)

// versionRe — разбор строки вида "Xray 26.6.27 (...)".
var versionRe = regexp.MustCompile(`Xray\s+(\d+)\.(\d+)\.(\d+)`)

// Run выполняет внешнюю команду с окружением Entware и возвращает вывод.
func Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = entwareEnv()
	return cmd.CombinedOutput()
}

// Bin возвращает путь к бинарю Xray.
func Bin() string {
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

// Xkeen возвращает путь к бинарю xkeen.
func Xkeen() string {
	if p, err := exec.LookPath("xkeen"); err == nil {
		return p
	}
	return "/opt/sbin/xkeen"
}

// Detect запускает `xray -version` и возвращает установленную версию и
// признак совпадения с поддерживаемой (version.Xray).
func Detect(ctx context.Context) (installed string, match bool) {
	for _, flag := range []string{"-version", "version"} {
		out, err := Run(ctx, Bin(), flag)
		if err != nil {
			continue
		}
		if v, ok := parseVersion(string(out)); ok {
			return v, v == version.Xray
		}
	}
	return "", false
}

// IsRunning сообщает, запущен ли процесс Xray.
func IsRunning(ctx context.Context) bool {
	out, err := Run(ctx, "ps")
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.Contains(line, "xray") && !strings.Contains(line, "xkprovider") {
			return true
		}
	}
	return false
}

// WriteOutbounds записывает 04_outbounds.json с прокси-outbound'ом.
func WriteOutbounds(dir string, proxy model.Outbound) error {
	payload := model.NewOutboundsCfg(proxy)
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, "04_outbounds.json") + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, "04_outbounds.json"))
}

// parseVersion разбирает строку версии из вывода `xray -version`.
func parseVersion(output string) (string, bool) {
	m := versionRe.FindStringSubmatch(output)
	if m == nil {
		return "", false
	}
	return m[1] + "." + m[2] + "." + m[3], true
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

// fileExists сообщает, существует ли файл по пути.
func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
