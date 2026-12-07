package services

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"xkeen-provider/internal/models"
	"xkeen-provider/internal/services/helpers"
	"xkeen-provider/internal/services/probe"
	"xkeen-provider/pkg/utils"
)

// exitIPTimeout — таймаут микроподключения.
const exitIPTimeout = 10 * time.Second

// NetStatsServiceImpl — определяет реальный (выходной) адрес узла микроподключением
// и измеряет до него ICMP-пинг с роутера.
type NetStatsServiceImpl struct {
	binary string
	run    func(ctx context.Context, name string, args ...string) ([]byte, error)
	probe  func(ctx context.Context, outbound models.Outbound) (string, error)
}

// NewNetStatsService создаёт сервис измерений.
func NewNetStatsService() *NetStatsServiceImpl {
	s := &NetStatsServiceImpl{
		binary: helpers.FindXray(),
		run:    helpers.RunCommand,
	}
	s.probe = s.probeExitIP
	return s
}

// ProbeExitIP определяет реальный (выходной) адрес узла микроподключением.
func (s *NetStatsServiceImpl) ProbeExitIP(ctx context.Context, outbound models.Outbound) (string, error) {
	return s.probe(ctx, outbound)
}

// Ping измеряет ICMP-пинг до заданного IP (как ping в консоли).
func (s *NetStatsServiceImpl) Ping(ctx context.Context, ip string) (int, error) {
	out, err := s.run(ctx, "ping", "-c", "1", "-W", "2", ip)
	if err != nil {
		utils.Warn("пинг " + ip + ": не отвечает")
		return 0, err
	}
	ms, ok := probe.ParsePingMS(string(out))
	if !ok {
		utils.Warn("пинг " + ip + ": не отвечает")
		return 0, fmt.Errorf("нет ответа")
	}
	utils.Info("пинг " + ip + ": " + helpers.Itoa(ms) + "мс")
	return ms, nil
}

// probeExitIP — микроподключение: временный Xray + SOCKS + HTTPS до ipify.
func (s *NetStatsServiceImpl) probeExitIP(ctx context.Context, outbound models.Outbound) (string, error) {
	port := probe.FreePort()
	if port == 0 {
		return "", fmt.Errorf("не удалось выделить порт")
	}
	cfgPath := filepath.Join(os.TempDir(), fmt.Sprintf("xkprovider-exitip-%d-%d.json", os.Getpid(), port))
	payload := map[string]any{
		"log": map[string]any{"loglevel": "error"},
		"inbounds": []any{map[string]any{
			"tag":      "socks-in",
			"listen":   "127.0.0.1",
			"port":     port,
			"protocol": "socks",
			"settings": map[string]any{"auth": "noauth", "udp": false},
		}},
		"outbounds": []any{outbound},
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(cfgPath, data, 0o600); err != nil {
		return "", err
	}

	cmd := exec.CommandContext(ctx, s.binary, "run", "-c", cfgPath)
	if err := cmd.Start(); err != nil {
		_ = os.Remove(cfgPath)
		return "", fmt.Errorf("не удалось запустить xray: %w", err)
	}
	defer func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
			_, _ = cmd.Process.Wait()
		}
		_ = os.Remove(cfgPath)
	}()

	if !probe.WaitPort(ctx, port, 3*time.Second) {
		return "", fmt.Errorf("временный Xray не поднял SOCKS-порт")
	}

	ip, err := probe.FetchExitIP(port, exitIPTimeout)
	if err != nil {
		return "", err
	}
	if ip == "" {
		return "", fmt.Errorf("выходной IP не получен")
	}
	return ip, nil
}
