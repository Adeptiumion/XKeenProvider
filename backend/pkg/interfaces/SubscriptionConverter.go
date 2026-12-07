package interfaces

import "context"

// SubscriptionConverter извлекает из сырого текста подписки массив vless-ссылок.
//
// Поддерживает base64-списки и plain-списки. Результат — строки вида
// "vless://...", которые затем по одной прогоняются через VlessConverter.
type SubscriptionConverter interface {
	// Extract возвращает список vless-ссылок, дедуплицированных по адресу.
	// Возвращает ошибку, если не удалось извлечь ни одной ссылки.
	Extract(ctx context.Context, raw string) ([]string, error)
}
