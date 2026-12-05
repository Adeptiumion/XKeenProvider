package models

// Xray26OutboundsCfg — конфиг outbound'ов для Xray >= 26.
//
// Транспорт xhttp, allowInsecure удалён — вместо него пиннинг сертификата.
type Xray26OutboundsCfg struct {
	OutboundsCfg
	version XrayVersion
}

// NewXray26OutboundsCfg создаёт адаптер для ядер поколения >= 26.
func NewXray26OutboundsCfg(v XrayVersion) *Xray26OutboundsCfg {
	return &Xray26OutboundsCfg{version: v}
}

// Adapt адаптирует outbound под ядро поколения >= 26.
func (c *Xray26OutboundsCfg) Adapt(outbound Outbound) (Outbound, string) {
	return adaptOutbound(outbound, c.version)
}
