package interfaces

import "context"

// SubscriptionConverter извлекает из сырого текста подписки массив ссылок.
//
// Поддерживает base64-списки ссылок и plain-ссылки. Результат — строки
// вида "vless://..." / "trojan://...", которые затем по одной прогоняются
// через VlessConverter.
type SubscriptionConverter interface {
	// Extract возвращает список vless/trojan-ссылок, дедуплицированных
	// по адресу. Возвращает ошибку, если не удалось извлечь ни одной ссылки.
	Extract(ctx context.Context, raw string) ([]string, error)
}
