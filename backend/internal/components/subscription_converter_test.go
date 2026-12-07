package components

import (
	"context"
	"encoding/base64"
	"testing"
)

func TestExtractPlainLinks(t *testing.T) {
	raw := "vless://a@1.1.1.1:443#Тест\ntrojan://b@2.2.2.2:443#Тест2\nvless://c@3.3.3.3:443#Тест3\n"
	links, err := NewSubscriptionConverter().Extract(context.Background(), raw)
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	// trojan-ссылка игнорируется.
	if len(links) != 2 {
		t.Fatalf("ожидались 2 ссылки, получено %d", len(links))
	}
}

func TestExtractBase64Links(t *testing.T) {
	payload := "vless://a@1.1.1.1:443#Финляндия\nvless://b@2.2.2.2:443#Германия\n"
	raw := base64.StdEncoding.EncodeToString([]byte(payload))
	links, err := NewSubscriptionConverter().Extract(context.Background(), raw)
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if len(links) != 2 {
		t.Fatalf("ожидались 2 ссылки, получено %d", len(links))
	}
}

func TestExtractDeduplicates(t *testing.T) {
	raw := "vless://a@1.1.1.1:443#А\nvless://a@1.1.1.1:443#Б\n"
	links, err := NewSubscriptionConverter().Extract(context.Background(), raw)
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if len(links) != 1 {
		t.Fatalf("ожидалась 1 ссылка после дедупликации, получено %d", len(links))
	}
}

func TestExtractEmpty(t *testing.T) {
	if _, err := NewSubscriptionConverter().Extract(context.Background(), ""); err == nil {
		t.Error("ожидалась ошибка для пустой подписки")
	}
}

func TestExtractGarbage(t *testing.T) {
	if _, err := NewSubscriptionConverter().Extract(context.Background(), "совсем не подписка"); err == nil {
		t.Error("ожидалась ошибка для мусора")
	}
}
