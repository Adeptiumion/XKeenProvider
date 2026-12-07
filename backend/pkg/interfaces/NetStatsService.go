package interfaces

import (
	"context"

	"xkeen-provider/internal/models"
)

// NetStatsService определяет реальный адрес VPN-сервера микроподключением и
// измеряет до него ICMP-пинг с роутера.
type NetStatsService interface {
	// CheckMany проверяет список узлов параллельно: для каждого определяет
	// реальный (выходной) адрес микроподключением и пингует его.
	CheckMany(ctx context.Context, nodes []models.Node) []models.NetStat
}
