package models

// WarmupResult — результат проверки одного узла во время прогрева.
type WarmupResult struct {
	// Node — имя узла.
	Node string `json:"node"`
	// OK — прошёл ли узел микроподключение.
	OK bool `json:"ok"`
	// ExitIP — выходной IP через узел.
	ExitIP string `json:"exit_ip"`
	// Ping — пинг через туннель, мс.
	Ping *int `json:"ping"`
	// Error — текст ошибки.
	Error string `json:"error"`
}
