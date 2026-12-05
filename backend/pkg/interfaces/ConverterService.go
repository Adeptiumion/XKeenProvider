package interfaces

import (
	"context"

	"xkeen-provider/internal/models"
)

// ConverterService конвертирует подписки и одиночные VLESS/Trojan-ссылки
// в список узлов, адаптированный под установленную версию Xray.
//
// Реализация выбирает подходящий VlessConverter по версии ядра (см.
// XrayVersionDetectorService) и прогоняет каждый outbound через
// соответствующий OutboundsCfg-адаптер, помечая несовместимые узлы
// в поле Node.Problem.
type ConverterService interface {
	// ConvertSubscription разбирает сырой текст подписки (base64-список
	// ссылок или plain-ссылки) в узлы.
	//
	// Битые/неподдерживаемые ссылки пропускаются; если не удалось разобрать
	// ни одной — возвращается ошибка.
	ConvertSubscription(ctx context.Context, raw string) ([]models.Node, error)

	// ConvertLink конвертирует одну vless:// или trojan:// ссылку в узел.
	ConvertLink(ctx context.Context, link string) (models.Node, error)
}
