package services

import (
	"context"
	"net"
	"strconv"
	"sync"

	"xkeen-provider/internal/models"
	"xkeen-provider/internal/services/helpers"
	"xkeen-provider/internal/services/probe"
	"xkeen-provider/pkg/utils"
)

// NetStatsServiceImpl — измеряет пинг и реальные адреса VPN-серверов.
//
// Реальный IP определяется реальным TCP-соединением (getpeername), а пинг —
// простым ICMP-пингом (как `ping` в консоли) до этого адреса.
type NetStatsServiceImpl struct {
	dial func(ctx context.Context, network, addr string) (net.Conn, error)
	run  func(ctx context.Context, name string, args ...string) ([]byte, error)
}

// NewNetStatsService создаёт сервис измерений.
func NewNetStatsService() *NetStatsServiceImpl {
	return &NetStatsServiceImpl{
		dial: func(ctx context.Context, network, addr string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, network, addr)
		},
		run: helpers.RunCommand,
	}
}

// PingMany измеряет реальный IP и ICMP-пинг для списка узлов параллельно.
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

// pingNode — реальный IP (TCP-соединение) + простой ICMP-пинг.
func (s *NetStatsServiceImpl) pingNode(ctx context.Context, node models.Node) models.NetStat {
	ip := s.realIP(ctx, node)
	if ip == "" {
		utils.Warn("пинг " + node.Name + ": не удалось определить реальный IP")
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

// realIP возвращает реальный IP сервера через TCP-соединение (getpeername).
// Если соединение не удалось — запасной вариант: разрешение DNS.
func (s *NetStatsServiceImpl) realIP(ctx context.Context, node models.Node) string {
	conn, err := s.dial(ctx, "tcp", net.JoinHostPort(node.Host, strconv.Itoa(node.Port)))
	if err != nil {
		return probe.ResolveIP(node.Host)
	}
	defer conn.Close()
	if ip := probe.RemoteIP(conn); ip != "" {
		return ip
	}
	return probe.ResolveIP(node.Host)
}
