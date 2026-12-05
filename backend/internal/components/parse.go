// Package components содержит переиспользуемые компоненты приложения:
// конвертеры ссылок и подписок, загрузчик подписок по HTTP.
package components

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"xkeen-provider/internal/models"
)

// proxyTag возвращает тег outbound'а, подставляя значение по умолчанию.
func proxyTag(tag string) string {
	if tag == "" {
		return models.ProxyTag
	}
	return tag
}

// firstOr возвращает value, если оно непустое, иначе fallback.
func firstOr(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

// parseLink разбирает одиночную vless:// / trojan:// ссылку в узел.
func parseLink(link, tag string) (models.Node, error) {
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil {
		return models.Node{}, fmt.Errorf("некорректная ссылка: %w", err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "vless" && scheme != "trojan" {
		return models.Node{}, fmt.Errorf("неподдерживаемая схема %q", scheme)
	}
	host := u.Hostname()
	if host == "" {
		return models.Node{}, fmt.Errorf("в ссылке отсутствует хост")
	}
	port := 443
	if p := u.Port(); p != "" {
		if n, err := strconv.Atoi(p); err == nil && n > 0 {
			port = n
		}
	}

	params := u.Query()
	get := func(key string) string { return params.Get(key) }

	// Идентификатор пользователя (uuid для vless, пароль для trojan).
	id := ""
	if u.User != nil {
		id = u.User.Username()
	}

	// Имя узла из фрагмента ссылки (проценты декодируются, как в Python).
	name := u.Fragment
	if strings.Contains(name, "%") {
		if dec, err := url.PathUnescape(name); err == nil {
			name = dec
		}
	}
	if name == "" {
		name = host
	}

	stream := buildStreamSettings(scheme, get, host)
	outbound := buildOutbound(scheme, host, id, get, stream, port, tag)
	return models.NewNode(name, host, port, outbound), nil
}

// buildStreamSettings собирает streamSettings из query-параметров ссылки.
//
// Канонический транспорт — xhttp; для старых ядер его переименует
// адаптер OutboundsCfg.
func buildStreamSettings(scheme string, get func(string) string, host string) map[string]any {
	network := get("type")
	if network == "" {
		network = "tcp"
	}
	security := get("security")
	if security == "" {
		if scheme == "trojan" {
			security = "tls"
		} else {
			security = "none"
		}
	}
	serverName := get("sni")
	if serverName == "" {
		serverName = host
	}
	stream := map[string]any{"network": network, "security": security}

	switch security {
	case "reality":
		// Reality: сертификат не проверяется, важны pbk/sid/sni/spx.
		stream["realitySettings"] = map[string]any{
			"serverName":  serverName,
			"fingerprint": firstOr(get("fp"), "chrome"),
			"publicKey":   get("pbk"),
			"shortId":     get("sid"),
			"spiderX":     firstOr(get("spx"), "/"),
		}
	case "tls":
		tls := map[string]any{
			"serverName":  serverName,
			"fingerprint": firstOr(get("fp"), "chrome"),
		}
		if alpn := get("alpn"); alpn != "" {
			var out []any
			for _, p := range strings.Split(alpn, ",") {
				if p = strings.TrimSpace(p); p != "" {
					out = append(out, p)
				}
			}
			tls["alpn"] = out
		}
		// Учитываем insecure-флаги ссылки; совместимость решит адаптер.
		if get("allowinsecure") == "1" || get("allowinsecure") == "true" ||
			get("insecure") == "1" || get("insecure") == "true" {
			tls["allowInsecure"] = true
		}
		stream["tlsSettings"] = tls
	}

	// Транспорт поверх TLS/Reality.
	switch network {
	case "ws":
		h := get("host")
		if h == "" {
			h = serverName
		}
		stream["wsSettings"] = map[string]any{
			"path":    firstOr(get("path"), "/"),
			"headers": map[string]any{"Host": h},
		}
	case "grpc":
		stream["grpcSettings"] = map[string]any{"serviceName": get("serviceName")}
	case "xhttp", "splithttp":
		h := get("host")
		if h == "" {
			h = serverName
		}
		stream["network"] = "xhttp" // канонический вид
		xhttp := map[string]any{
			"path": firstOr(get("path"), "/"),
			"host": h,
			"mode": firstOr(get("mode"), "auto"),
		}
		if extra := get("extra"); extra != "" {
			var v any
			if json.Unmarshal([]byte(extra), &v) == nil {
				xhttp["extra"] = v
			}
		}
		stream["xhttpSettings"] = xhttp
	}
	return stream
}

// buildOutbound собирает outbound под протокол ссылки.
func buildOutbound(scheme, host, id string, get func(string) string, stream map[string]any, port int, tag string) models.Outbound {
	if scheme == "vless" {
		return models.Outbound{
			"tag":      tag,
			"protocol": "vless",
			"settings": map[string]any{
				"vnext": []any{
					map[string]any{
						"address": host,
						"port":    port,
						"users": []any{
							map[string]any{
								"id":         id,
								"encryption": "none",
								"flow":       get("flow"),
							},
						},
					},
				},
			},
			"streamSettings": stream,
		}
	}
	return models.Outbound{
		"tag":      tag,
		"protocol": "trojan",
		"settings": map[string]any{
			"servers": []any{
				map[string]any{
					"address":  host,
					"port":     port,
					"password": id,
				},
			},
		},
		"streamSettings": stream,
	}
}
