package components

import (
	"context"
	"fmt"
	"strings"
)

// SubscriptionConverterImpl — извлекает vless/trojan-ссылки из сырого текста
// подписки (base64-списки и plain-ссылки).
type SubscriptionConverterImpl struct{}

// NewSubscriptionConverter создаёт конвертер подписок.
func NewSubscriptionConverter() *SubscriptionConverterImpl {
	return &SubscriptionConverterImpl{}
}

// Extract возвращает дедуплицированный список ссылок из base64/plain-подписки.
func (c *SubscriptionConverterImpl) Extract(_ context.Context, raw string) ([]string, error) {
	text := strings.TrimSpace(raw)
	if text == "" {
		return nil, fmt.Errorf("пустой текст подписки")
	}
	if !strings.Contains(text, "://") {
		text = decodeBase64(text)
	}
	links := extractPlainLinks(text)
	if len(links) == 0 {
		return nil, fmt.Errorf("в подписке не найдено ни одной vless/trojan-ссылки")
	}
	return dedupeLinks(links), nil
}
