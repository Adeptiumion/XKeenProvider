package model

// OutboundsCfg — сущность файла 04_outbounds.json: прокси-outbound плюс
// служебные direct/block, на которые ссылается routing.
type OutboundsCfg struct {
	Outbounds []Outbound `json:"outbounds"`
}

// NewOutboundsCfg собирает конфиг с прокси-outbound'ом и служебными direct/block.
func NewOutboundsCfg(proxy Outbound) OutboundsCfg {
	return OutboundsCfg{Outbounds: append([]Outbound{proxy}, ServiceOutbounds()...)}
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
