package models

// WarmupResult — результат проверки одного узла во время прогрева.
type WarmupResult struct {
	// Node — имя узла.
	Node string `json:"node"`
	// OK — ответил ли сервер на пинг.
	OK bool `json:"ok"`
	// Ping — ICMP-пинг, мс.
	Ping *int `json:"ping"`
	// Error — текст ошибки.
	Error string `json:"error"`
}
