package services

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"xkeen-provider/internal/models"
	"xkeen-provider/internal/services/helpers"
	"xkeen-provider/internal/services/probe"
	"xkeen-provider/pkg/utils"
)

// exitIPTimeout — таймаут микроподключения.
const exitIPTimeout = 10 * time.Second

// NetStatsServiceImpl — определяет реальный (выходной) адрес узла микроподключением
// и измеряет до него простой ICMP-пинг с роутера.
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

// CheckMany проверяет список узлов: микроподключения идут последовательно
// (один временный xray за раз, чтобы не перегружать роутер), а ICMP-пинги —
// параллельно горутинами.
func (s *NetStatsServiceImpl) CheckMany(ctx context.Context, nodes []models.Node) []models.NetStat {
	utils.Info("проверка: " + helpers.Itoa(len(nodes)) + " узлов")
	stats := make([]models.NetStat, len(nodes))

	// 1) Реальные адреса через микроподключение — последовательно.
	for i := range nodes {
		ip, err := s.probe(ctx, nodes[i].Outbound)
		if err != nil {
			utils.Warn("микроподключение " + nodes[i].Name + ": " + err.Error())
			continue
		}
		stats[i].RealIP = ip
		utils.Info("реальный адрес " + nodes[i].Name + ": " + ip)
	}

	// 2) ICMP-пинг до реальных адресов — параллельно.
	var wg sync.WaitGroup
	for i := range nodes {
		if stats[i].RealIP == "" {
			continue
		}
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if ms, err := s.ping(ctx, stats[i].RealIP); err == nil {
				stats[i].Ping = helpers.IntPtr(ms)
			}
		}(i)
	}
	wg.Wait()
	return stats
}

// ping — простой ICMP-пинг до заданного IP (как ping в консоли).
func (s *NetStatsServiceImpl) ping(ctx context.Context, ip string) (int, error) {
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
//
// Возвращает реальный (выходной) адрес узла. Основной xkeen не трогается.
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
			_, _ = cmd.Process.Wait() // reaping, чтобы не оставались зомби-xray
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
