package interfaces

import (
	"context"

	"xkeen-provider/internal/models"
)

// NetStatsService измеряет пинг VPN-серверов простым ICMP-пингом (как ping
// в консоли) с роутера до реального адреса сервера.
type NetStatsService interface {
	// PingMany измеряет пинг и фактический IP для списка узлов.
	//
	// Проверки выполняются параллельно: по одной горутине на узел.
	PingMany(ctx context.Context, nodes []models.Node) []models.NetStat
}
