package models

// NetStat — статистика VPN-сервера: реальный адрес и простой пинг.
type NetStat struct {
	// RealIP — фактический IP-адрес сервера (после разрешения DNS).
	RealIP string `json:"real_ip"`
	// Ping — ICMP-пинг в миллисекундах (nil, если сервер не ответил).
	Ping *int `json:"ping"`
}
