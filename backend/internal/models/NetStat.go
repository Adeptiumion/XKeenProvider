package models

// NetStat — статистика VPN-сервера: реальный адрес и реальный пинг.
type NetStat struct {
	// RealIP — фактический IP-адрес, на который установилось TCP-соединение.
	RealIP string `json:"real_ip"`
	// Ping — TCP-пинг в миллисекундах (nil, если узел не ответил).
	Ping *int `json:"ping"`
	// ExitIP — выходной IP, полученный микроподключением через узел.
	ExitIP string `json:"exit_ip"`
	// ExitPing — пинг через туннель (время микроподключения), мс.
	ExitPing *int `json:"exit_ping"`
	// Checked — микроподключение выполнялось.
	Checked bool `json:"checked"`
	// Err — ошибка измерения (если была).
	Err error `json:"-"`
}
