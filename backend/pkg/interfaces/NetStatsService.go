package interfaces

import (
	"context"

	"xkeen-provider/internal/models"
)

// NetStatsService измеряет пинг и реальные адреса VPN-серверов.
//
// «Реальный адрес» — фактический IP, на который установилось соединение
// (после разрешения DNS, с учётом CDN/round-robin), а «реальный пинг» —
// время микроподключения через узел (время запроса выходного IP).
type NetStatsService interface {
	// PingMany измеряет TCP-пинг и фактический IP для списка узлов.
	//
	// Проверки выполняются параллельно: по одной горутине на узел, чтобы
	// при большом числе серверов измерение занимало время одного запроса,
	// а не суммы.
	PingMany(ctx context.Context, nodes []models.Node) []models.NetStat

	// ProbeExitIP проверяет узел реальным микроподключением: поднимает
	// временный Xray с SOCKS-инбаундом, делает один HTTPS-запрос к сервису
	// определения выходного IP через SOCKS5 и убивает процесс. Возвращает
	// выходной IP и пинг через туннель.
	//
	// Основной xkeen и 04_outbounds.json не трогаются, активный узел
	// не переключается.
	ProbeExitIP(ctx context.Context, outbound models.Outbound) (models.NetStat, error)
}
