package services

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"xkeen-provider/internal/models"
	"xkeen-provider/internal/services/helpers"
	"xkeen-provider/internal/services/probe"
	"xkeen-provider/pkg/utils"
)

// Параметры измерений.
const (
	pingAttempts  = 3
	pingTimeout   = 2 * time.Second
	exitIPTimeout = 10 * time.Second
)

// NetStatsServiceImpl — измеряет TCP-пинг и реальные адреса, микроподключения.
type NetStatsServiceImpl struct {
	attempts int
	timeout  time.Duration
	binary   string
	dial     func(ctx context.Context, network, addr string) (net.Conn, error)

	probeMu sync.Mutex
}

// NewNetStatsService создаёт сервис измерений.
func NewNetStatsService(binary string) *NetStatsServiceImpl {
	if binary == "" {
		binary = helpers.FindXray()
	}
	return &NetStatsServiceImpl{
		attempts: pingAttempts,
		timeout:  pingTimeout,
		binary:   binary,
		dial: func(ctx context.Context, network, addr string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, network, addr)
		},
	}
}

// PingMany измеряет TCP-пинг и фактический IP для списка узлов параллельно.
func (s *NetStatsServiceImpl) PingMany(ctx context.Context, nodes []models.Node) []models.NetStat {
	utils.Info("пинг: " + helpers.Itoa(len(nodes)) + " узлов параллельно")
	stats := make([]models.NetStat, len(nodes))
	var wg sync.WaitGroup
	for i := range nodes {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			stats[i] = s.probe(ctx, nodes[i])
		}(i)
	}
	wg.Wait()
	return stats
}

// probe — TCP-проба: замер handshake и фактический адрес из getpeername.
func (s *NetStatsServiceImpl) probe(ctx context.Context, node models.Node) models.NetStat {
	target := probe.DialHost(node)
	best := -1
	realIP := ""
	for i := 0; i < s.attempts; i++ {
		start := time.Now()
		conn, err := s.dial(ctx, "tcp", net.JoinHostPort(target, strconv.Itoa(node.Port)))
		if err != nil {
			continue
		}
		realIP = probe.RemoteIP(conn)
		_ = conn.Close()
		if ms := int(time.Since(start).Milliseconds()); best < 0 || ms < best {
			best = ms
		}
	}
	stat := models.NetStat{RealIP: realIP}
	if best >= 0 {
		stat.Ping = helpers.IntPtr(best)
		utils.Info("TCP-пинг " + node.Name + ": лучший " + helpers.Itoa(best) + "мс, реальный адрес " + realIP)
	} else {
		utils.Warn("TCP-пинг " + node.Name + ": узел недоступен (" + target + ":" + helpers.Itoa(node.Port) + ")")
	}
	return stat
}

// ProbeExitIP проверяет узел реальным микроподключением.
//
// Поднимает временный Xray с SOCKS-инбаундом, делает один HTTPS-запрос
// через SOCKS5 и убивает процесс. Основной xkeen не трогается.
func (s *NetStatsServiceImpl) ProbeExitIP(ctx context.Context, outbound models.Outbound) (models.NetStat, error) {
	s.probeMu.Lock()
	defer s.probeMu.Unlock()

	port := probe.FreePort()
	utils.Debug("exitip: временный Xray на порту " + helpers.Itoa(port))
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
		return models.NetStat{}, err
	}
	if err := os.WriteFile(cfgPath, data, 0o600); err != nil {
		return models.NetStat{}, err
	}

	cmd := exec.CommandContext(ctx, s.binary, "run", "-c", cfgPath)
	if err := cmd.Start(); err != nil {
		_ = os.Remove(cfgPath)
		return models.NetStat{}, err
	}
	defer func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
			_, _ = cmd.Process.Wait() // reaping, чтобы не оставались зомби-xray
		}
		_ = os.Remove(cfgPath)
	}()

	if !probe.WaitPort(ctx, port, 3*time.Second) {
		utils.Warn("exitip: временный Xray не поднял SOCKS-порт")
		return models.NetStat{}, fmt.Errorf("временный Xray не поднял SOCKS-порт")
	}

	start := time.Now()
	ip, err := probe.FetchExitIP(port, exitIPTimeout)
	if err != nil {
		return models.NetStat{}, err
	}
	if ip == "" {
		return models.NetStat{}, fmt.Errorf("выходной IP не получен — узел не пропускает трафик")
	}
	ms := int(time.Since(start).Milliseconds())
	utils.Info("exitip: " + ip + " за " + helpers.Itoa(ms) + "мс")
	return models.NetStat{ExitIP: ip, ExitPing: helpers.IntPtr(ms), Checked: true}, nil
}
