package models

// Xray25OutboundsCfg — конфиг outbound'ов для Xray 25.x.
//
// Транспорт xhttp, allowInsecure ещё разрешён.
type Xray25OutboundsCfg struct {
	OutboundsCfg
	version XrayVersion
}

// NewXray25OutboundsCfg создаёт адаптер для ядер поколения 25.x.
func NewXray25OutboundsCfg(v XrayVersion) *Xray25OutboundsCfg {
	return &Xray25OutboundsCfg{version: v}
}

// Adapt адаптирует outbound под ядро поколения 25.x.
func (c *Xray25OutboundsCfg) Adapt(outbound Outbound) (Outbound, string) {
	return adaptOutbound(outbound, c.version)
}
