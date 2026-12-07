// Package fetch загружает текст подписки по HTTP(S).
package fetch

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"time"
)

// userAgent — обязательный заголовок User-Agent: подписка Wizard отдаёт
// JSON-массив конфигов только с этим UA.
const userAgent = "v2rayNG/1.8.0"

// maxSubscriptionBytes — предельный размер подписки (10 МБ).
const maxSubscriptionBytes = 10 << 20

// Client — загрузчик текста подписки.
type Client struct {
	http *http.Client
}

// New создаёт загрузчик с заданным таймаутом. Проверка сертификата отключена
// осознанно: сервис живёт в доверенной LAN, а на роутере часто нет CA-бандла.
func New(timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec
	}
	return &Client{http: &http.Client{Timeout: timeout, Transport: transport}}
}

// Get загружает текст подписки по URL.
func (c *Client) Get(ctx context.Context, url string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", fmt.Errorf("некорректный URL: %w", err)
	}
	req.Header.Set("User-Agent", userAgent)

	resp, err := c.http.Do(req)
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
