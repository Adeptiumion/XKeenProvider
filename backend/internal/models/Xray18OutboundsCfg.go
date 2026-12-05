package models

// Xray18OutboundsCfg — конфиг outbound'ов для Xray < 25.
//
// Транспорт splithttp, allowInsecure разрешён, Reality поддерживается.
type Xray18OutboundsCfg struct {
	OutboundsCfg
	version XrayVersion
}

// NewXray18OutboundsCfg создаёт адаптер для ядер поколения < 25.
func NewXray18OutboundsCfg(v XrayVersion) *Xray18OutboundsCfg {
	return &Xray18OutboundsCfg{version: v}
}

// Adapt адаптирует outbound под ядро поколения < 25.
func (c *Xray18OutboundsCfg) Adapt(outbound Outbound) (Outbound, string) {
	return adaptOutbound(outbound, c.version)
}
