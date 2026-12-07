// Package netstat измеряет TCP-пинг и реальные адреса VPN-серверов, а также
// проверяет узлы микроподключением через временный Xray.
package netstat

import (
	"context"
	"net"
	"strconv"
	"sync"
	"time"

	"xkeen-provider/internal/model"
	"xkeen-provider/pkg/logger"
)

// Параметры измерений.
const (
	pingAttempts = 3
	pingTimeout  = 2 * time.Second
)

// Service — сервис измерений.
type Service struct {
	binary string
	dial   func(ctx context.Context, network, addr string) (net.Conn, error)
	mu     sync.Mutex // сериализует микроподключения (одно ядро xray за раз)
}

// New создаёт сервис измерений с заданным бинарём Xray.
func New(binary string) *Service {
	return &Service{
		binary: binary,
		dial: func(ctx context.Context, network, addr string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, network, addr)
		},
	}
}

// PingMany измеряет TCP-пинг и фактический IP для списка узлов параллельно.
func (s *Service) PingMany(ctx context.Context, nodes []model.Node) []model.NetStat {
	logger.Info("пинг: " + strconv.Itoa(len(nodes)) + " узлов параллельно")
	stats := make([]model.NetStat, len(nodes))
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
func (s *Service) probe(ctx context.Context, node model.Node) model.NetStat {
	target := dialHost(node)
	best := -1
	realIP := ""
	for i := 0; i < pingAttempts; i++ {
		start := time.Now()
		conn, err := s.dial(ctx, "tcp", net.JoinHostPort(target, strconv.Itoa(node.Port)))
		if err != nil {
			continue
		}
		realIP = remoteIP(conn)
		_ = conn.Close()
		if ms := int(time.Since(start).Milliseconds()); best < 0 || ms < best {
			best = ms
		}
	}
	stat := model.NetStat{RealIP: realIP}
	if best >= 0 {
		stat.Ping = intPtr(best)
		logger.Info("TCP-пинг " + node.Name + ": лучший " + strconv.Itoa(best) + "мс, реальный адрес " + realIP)
	} else {
		logger.Warn("TCP-пинг " + node.Name + ": узел недоступен (" + target + ":" + strconv.Itoa(node.Port) + ")")
	}
	return stat
}

// dialHost — чем реально подключаться для TCP-пинга. Если в host сохранён IP,
// а serverName — домен, резолвящийся в тот же IP, подключаемся по домену.
func dialHost(node model.Node) string {
	if !isIP(node.Host) {
		return node.Host
	}
	name := serverName(node.Outbound)
	if name == "" {
		return node.Host
	}
	ips, err := net.LookupIP(name)
	if err != nil {
		return node.Host
	}
	for _, ip := range ips {
		if ip.String() == node.Host {
			return name
		}
	}
	return node.Host
}

// serverName достаёт домен из TLS/Reality serverName, если это не IP.
func serverName(outbound model.Outbound) string {
	stream, _ := outbound["streamSettings"].(map[string]any)
	for _, key := range []string{"realitySettings", "tlsSettings"} {
		section, _ := stream[key].(map[string]any)
		name, _ := section["serverName"].(string)
		if name == "" {
			name, _ = section["host"].(string)
		}
		if name != "" && !isIP(name) {
			return name
		}
	}
	return ""
}

// remoteIP — IP-адрес удалённой стороны соединения.
func remoteIP(conn net.Conn) string {
	if addr, ok := conn.RemoteAddr().(*net.TCPAddr); ok {
		return addr.IP.String()
	}
	host, _, err := net.SplitHostPort(conn.RemoteAddr().String())
	if err != nil {
		return ""
	}
	return host
}

// isIP сообщает, является ли строка IP-литералом.
func isIP(value string) bool {
	return net.ParseIP(value) != nil
}

// intPtr возвращает указатель на int.
func intPtr(v int) *int {
	return &v
}
