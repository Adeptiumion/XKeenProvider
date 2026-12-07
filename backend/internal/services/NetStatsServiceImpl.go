package services

import (
	"context"
	"sync"

	"xkeen-provider/internal/models"
	"xkeen-provider/internal/services/helpers"
	"xkeen-provider/internal/services/probe"
	"xkeen-provider/pkg/utils"
)

// NetStatsServiceImpl — измеряет пинг и реальные адреса VPN-серверов простым
// ICMP-пингом (как `ping` в консоли) с роутера до реального адреса сервера.
type NetStatsServiceImpl struct {
	run func(ctx context.Context, name string, args ...string) ([]byte, error)
}

// NewNetStatsService создаёт сервис измерений.
func NewNetStatsService() *NetStatsServiceImpl {
	return &NetStatsServiceImpl{run: helpers.RunCommand}
}

// PingMany измеряет ICMP-пинг и фактический IP для списка узлов параллельно.
func (s *NetStatsServiceImpl) PingMany(ctx context.Context, nodes []models.Node) []models.NetStat {
	utils.Info("пинг: " + helpers.Itoa(len(nodes)) + " узлов параллельно")
	stats := make([]models.NetStat, len(nodes))
	var wg sync.WaitGroup
	for i := range nodes {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			stats[i] = s.pingNode(ctx, nodes[i])
		}(i)
	}
	wg.Wait()
	return stats
}

// pingNode — один ICMP-пинг до реального адреса сервера.
func (s *NetStatsServiceImpl) pingNode(ctx context.Context, node models.Node) models.NetStat {
	ip := probe.ResolveIP(node.Host)
	if ip == "" {
		utils.Warn("пинг " + node.Name + ": не удалось разрешить адрес " + node.Host)
		return models.NetStat{}
	}

	out, err := s.run(ctx, "ping", "-c", "1", "-W", "2", ip)
	if err != nil {
		utils.Warn("пинг " + node.Name + ": " + ip + " не отвечает")
		return models.NetStat{RealIP: ip}
	}

	ms, ok := probe.ParsePingMS(string(out))
	if !ok {
		utils.Warn("пинг " + node.Name + ": " + ip + " не отвечает")
		return models.NetStat{RealIP: ip}
	}
	utils.Info("пинг " + node.Name + ": " + ip + " за " + helpers.Itoa(ms) + "мс")
	return models.NetStat{RealIP: ip, Ping: helpers.IntPtr(ms)}
}
