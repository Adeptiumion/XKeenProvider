package components

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"time"
)

// userAgent — заголовок User-Agent при загрузке подписки.
const userAgent = "v2rayNG/1.8.0"

// maxSubscriptionBytes — предельный размер подписки (10 МБ).
const maxSubscriptionBytes = 10 << 20

// HttpFetcher — загрузка текста подписки по HTTP(S).
//
// Проверка сертификата отключена осознанно: сервис живёт в доверенной LAN,
// а на роутере часто нет актуального CA-бандла.
type HttpFetcher struct {
	client *http.Client
}

// NewHttpFetcher создаёт загрузчик с заданным таймаутом.
func NewHttpFetcher(timeout time.Duration) *HttpFetcher {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec
	}
	return &HttpFetcher{
		client: &http.Client{Timeout: timeout, Transport: transport},
	}
}

// Fetch загружает текст подписки по URL.
func (f *HttpFetcher) Fetch(ctx context.Context, url string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", fmt.Errorf("некорректный URL: %w", err)
	}
	req.Header.Set("User-Agent", userAgent)

	resp, err := f.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("не удалось скачать подписку: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("подписка вернула HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxSubscriptionBytes))
	if err != nil {
		return "", fmt.Errorf("не удалось прочитать подписку: %w", err)
	}
	return string(body), nil
}
