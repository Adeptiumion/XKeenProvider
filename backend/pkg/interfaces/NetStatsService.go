package interfaces

import (
	"context"

	"xkeen-provider/internal/models"
)

// NetStatsService измеряет пинг и реальные адреса VPN-серверов.
//
// «Реальный адрес» — фактический IP, на который установилось соединение,
// а «реальный пинг» — время микроподключения через узел.
type NetStatsService interface {
	// PingMany измеряет TCP-пинг и фактический IP для списка узлов.
	//
	// Проверки выполняются параллельно: по одной горутине на узел.
	PingMany(ctx context.Context, nodes []models.Node) []models.NetStat

	// ProbeExitIP проверяет узел реальным микроподключением: поднимает
	// временный Xray с SOCKS-инбаундом, делает один HTTPS-запрос через SOCKS5
	// и убивает процесс. Возвращает выходной IP и пинг через туннель.
	//
	// Основной xkeen и 04_outbounds.json не трогаются.
	ProbeExitIP(ctx context.Context, outbound models.Outbound) (models.NetStat, error)
}
