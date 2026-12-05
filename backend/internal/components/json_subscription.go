package components

import (
	"encoding/json"
	"strings"

	"xkeen-provider/internal/models"
)

// ParseJSONSubscription разбирает JSON-массив полных Xray-конфигов панели
// в узлы. Возвращает (узлы, ok); ok == false, если текст — не JSON-конфиг.
//
// Из каждого конфига берётся первый прокси-outbound (vless/vmess/trojan/ss),
// имя узла — из remarks/remark/name/tag.
func ParseJSONSubscription(raw, tag string) ([]models.Node, bool) {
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

	var nodes []models.Node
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
				break // в одном конфиге берём первый прокси-outbound
			}
		}
	}
	return nodes, true
}

// outboundToNode превращает outbound-объект в узел (порт OutboundParser.parse).
func outboundToNode(raw map[string]any, name, tag string) (models.Node, bool) {
	switch raw["protocol"] {
	case "vless", "vmess", "trojan", "shadowsocks":
	default:
		return models.Node{}, false
	}
	outbound := models.Outbound(raw).Clone()
	outbound["tag"] = proxyTag(tag) // пустой тег -> дефолтный vless-reality
	host, port, ok := outbound.Endpoint()
	if !ok {
		return models.Node{}, false
	}
	if name == "" {
		name = host
	}
	return models.NewNode(name, host, port, outbound), true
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
