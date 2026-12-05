package models

// ProxyTag — тег прокси-outbound'а; обязан совпадать с 05_routing.json.
const ProxyTag = "vless-reality"

// OutboundsCfg — сущность файла 04_outbounds.json.
//
// Базовый тип содержит список outbound'ов. Конкретные поколения формата
// (Xray18/25/26) наследуют его и переопределяют адаптацию outbound'ов
// под свою версию ядра.
type OutboundsCfg struct {
	// Outbounds — список outbound-объектов.
	Outbounds []Outbound `json:"outbounds"`
}

// NewOutboundsCfg собирает конфиг с прокси-outbound'ом и служебными direct/block.
func NewOutboundsCfg(proxy Outbound) OutboundsCfg {
	outbounds := make([]Outbound, 0, 3)
	outbounds = append(outbounds, proxy)
	outbounds = append(outbounds, ServiceOutbounds()...)
	return OutboundsCfg{Outbounds: outbounds}
}

// ServiceOutbounds — служебные outbound'ы, на которые ссылается routing.
func ServiceOutbounds() []Outbound {
	return []Outbound{
		{"tag": "direct", "protocol": "freedom"},
		{
			"tag":      "block",
			"protocol": "blackhole",
			"settings": map[string]any{"response": map[string]any{"type": "http"}},
		},
	}
}
