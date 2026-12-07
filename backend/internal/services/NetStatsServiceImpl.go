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

// NetStatsServiceImpl — определяет реальный адрес узла микроподключением и
// измеряет до него простой ICMP-пинг с роутера.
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

// CheckMany определяет реальный адрес и пинг для списка узлов параллельно.
func (s *NetStatsServiceImpl) CheckMany(ctx context.Context, nodes []models.Node) []models.NetStat {
	utils.Info("проверка: " + helpers.Itoa(len(nodes)) + " узлов параллельно")
	stats := make([]models.NetStat, len(nodes))
	var wg sync.WaitGroup
	for i := range nodes {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			stats[i], _ = s.check(ctx, nodes[i])
		}(i)
	}
	wg.Wait()
	return stats
}

// check — один узел: микроподключение → реальный адрес, затем ICMP-пинг до него.
func (s *NetStatsServiceImpl) check(ctx context.Context, node models.Node) (models.NetStat, error) {
	exitIP, err := s.probe(ctx, node.Outbound)
	if err != nil {
		return models.NetStat{}, err
	}
	if exitIP == "" {
		return models.NetStat{}, fmt.Errorf("реальный адрес не получен — узел не пропускает трафик")
	}

	st := models.NetStat{RealIP: exitIP}
	if ms, err := s.ping(ctx, exitIP); err == nil {
		st.Ping = helpers.IntPtr(ms)
	}
	return st, nil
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
		return "", err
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
	utils.Info("реальный адрес: " + ip)
	return ip, nil
}
