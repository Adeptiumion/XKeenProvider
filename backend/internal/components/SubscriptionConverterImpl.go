package components

import (
	"context"
	"fmt"
	"strings"
)

// SubscriptionConverterImpl — извлекает vless-ссылки из сырого текста
// подписки (base64-списки и plain-списки).
type SubscriptionConverterImpl struct{}

// NewSubscriptionConverter создаёт конвертер подписок.
func NewSubscriptionConverter() *SubscriptionConverterImpl {
	return &SubscriptionConverterImpl{}
}

// Extract возвращает дедуплицированный список vless-ссылок из base64/plain.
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
		return nil, fmt.Errorf("в подписке не найдено ни одной vless-ссылки")
	}
	return dedupeLinks(links), nil
}
