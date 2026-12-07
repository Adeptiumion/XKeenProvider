package interfaces

import (
	"context"

	"xkeen-provider/internal/models"
)

// ConverterService конвертирует подписки и одиночные vless-ссылки в узлы.
//
// Реализация прогоняет каждую ссылку через VlessConverter и чистит имя/флаг,
// а JSON-подписки разбирает напрямую.
type ConverterService interface {
	// ConvertSubscription разбирает сырой текст подписки (base64-список,
	// plain-список vless-ссылок или JSON-массив конфигов) в узлы.
	//
	// Битые/неподдерживаемые ссылки пропускаются; если не удалось разобрать
	// ни одной — возвращается ошибка.
	ConvertSubscription(ctx context.Context, raw string) ([]models.Node, error)

	// ConvertLink конвертирует одну vless:// ссылку в узел.
	ConvertLink(ctx context.Context, link string) (models.Node, error)
}
