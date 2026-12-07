package convert

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"xkeen-provider/internal/model"
)

// extractLinks достаёт строки vless:// из текста подписки.
func extractLinks(text string) []string {
	var links []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if strings.HasPrefix(line, "vless://") {
			links = append(links, line)
		}
	}
	return links
}

// dedupeLinks убирает дубли vless-ссылок по host:port.
func dedupeLinks(links []string) []string {
	seen := make(map[string]bool)
	out := make([]string, 0, len(links))
	for _, link := range links {
		u, err := url.Parse(link)
		if err != nil {
			continue
		}
		port := u.Port()
		if port == "" {
			port = "443"
		}
		key := u.Hostname() + ":" + port
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, link)
	}
	return out
}

// decodeBase64 декодирует base64 (обычный и url-safe), удаляя пробелы/переносы.
func decodeBase64(text string) string {
	compact := strings.Join(strings.Fields(text), "")
	if compact == "" {
		return ""
	}
	padding := strings.Repeat("=", (4-len(compact)%4)%4)
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.URLEncoding} {
		if b, err := enc.DecodeString(compact + padding); err == nil {
			return string(b)
		}
	}
	return ""
}

// extractSubscription извлекает дедуплицированный список vless-ссылок из
// base64/plain-подписки.
func extractSubscription(raw string) ([]string, error) {
	text := strings.TrimSpace(raw)
	if text == "" {
		return nil, fmt.Errorf("пустой текст подписки")
	}
	if !strings.Contains(text, "://") {
		text = decodeBase64(text)
	}
	links := extractLinks(text)
	if len(links) == 0 {
		return nil, fmt.Errorf("в подписке не найдено ни одной vless-ссылки")
	}
	return dedupeLinks(links), nil
}

// Links извлекает список vless-ссылок из подписки (base64/plain).
// Используется для кэша subscription.json.
func Links(raw string) []string {
	text := strings.TrimSpace(raw)
	if !strings.Contains(text, "://") {
		text = decodeBase64(text)
	}
	return dedupeLinks(extractLinks(text))
}

// parseJSONSubscription разбирает JSON-массив полных Xray-конфигов в узлы.
// Возвращает (узлы, ok); ok == false, если текст — не JSON-конфиг.
func parseJSONSubscription(raw, tag string) ([]model.Node, bool) {
	text := strings.TrimSpace(raw)
	if text == "" || (text[0] != '[' && text[0] != '{') {
		return nil, false
	}
	var data any
	if err := json.Unmarshal([]byte(text), &data); err != nil {
		return nil, false
	}
	items, ok := data.([]any)
	if !ok {
		items = []any{data}
	}

	var nodes []model.Node
	for _, item := range items {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		outbounds, _ := m["outbounds"].([]any)
		candidates := outbounds
		if len(candidates) == 0 {
			candidates = []any{m}
		}
		name := firstString(m["remarks"], m["remark"], m["name"], m["tag"])
		for _, cand := range candidates {
			cm, ok := cand.(map[string]any)
			if !ok {
				continue
			}
			if node, ok := outboundToNode(cm, name, tag); ok {
				nodes = append(nodes, node)
				break // берём первый vless-outbound в конфиге
			}
		}
	}
	return nodes, true
}

// outboundToNode превращает vless-outbound в узел.
func outboundToNode(raw map[string]any, name, tag string) (model.Node, bool) {
	if raw["protocol"] != "vless" {
		return model.Node{}, false
	}
	outbound := model.Outbound(raw).Clone()
	outbound["tag"] = proxyTag(tag) // пустой тег -> дефолтный vless-reality
	host, port, ok := outbound.Endpoint()
	if !ok {
		return model.Node{}, false
	}
	if name == "" {
		name = host
	}
	return model.NewNode(name, host, port, outbound), true
}

// firstString возвращает первую непустую строку из набора значений.
func firstString(values ...any) string {
	for _, v := range values {
		if s, ok := v.(string); ok && s != "" {
			return s
		}
	}
	return ""
}
