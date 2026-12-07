package interfaces

import (
	"context"

	"xkeen-provider/internal/models"
)

// NetStatsService — примитивы измерения: микроподключение (реальный адрес)
// и ICMP-пинг.
type NetStatsService interface {
	// ProbeExitIP определяет реальный (выходной) адрес узла микроподключением
	// через временный Xray.
	ProbeExitIP(ctx context.Context, outbound models.Outbound) (string, error)

	// Ping измеряет ICMP-пинг до заданного IP с роутера.
	Ping(ctx context.Context, ip string) (int, error)
}
