package model

import "time"

// Candidate — узел-кандидат при смене хоста в журнале проверок.
type Candidate struct {
	Name string `json:"name"`
	Host string `json:"host"`
	IP   string `json:"ip"`
	// Ping — TCP-пинг, мс.
	Ping *int `json:"ping"`
	// Exit — пинг через туннель, мс.
	Exit *int `json:"exit_ms"`
}

// CheckEntry — запись журнала проверок соединения.
type CheckEntry struct {
	// Time — момент проверки.
	Time time.Time `json:"time"`
	// Kind — «check» (проверка жив/не жив) или «switch» (смена хоста).
	Kind string `json:"kind"`
	// Node — имя узла.
	Node string `json:"node"`
	// Host — адрес узла.
	Host string `json:"host"`
	// Alive — жив ли узел (для Kind=check).
	Alive bool `json:"alive"`
	// Ping — пинг через туннель, мс.
	Ping *int `json:"ping"`
	// Candidates — кандидаты на замену (для Kind=switch).
	Candidates []Candidate `json:"candidates,omitempty"`
	// Chosen — выбранный узел (для Kind=switch).
	Chosen string `json:"chosen,omitempty"`
	// Error — текст ошибки, если проверка/переключение не удались.
	Error string `json:"error,omitempty"`
}

// WarmupResult — результат проверки одного узла во время прогрева.
type WarmupResult struct {
	Node   string `json:"node"`
	OK     bool   `json:"ok"`
	ExitIP string `json:"exit_ip"`
	Ping   *int   `json:"ping"`
	Error  string `json:"error"`
}

// WarmupEntry — запись журнала прогрева (один полный прогон по всем узлам).
type WarmupEntry struct {
	// Time — момент завершения прогрева.
	Time time.Time `json:"time"`
	// Total — всего узлов.
	Total int `json:"total"`
	// Alive — сколько узлов ответили.
	Alive int `json:"alive"`
	// Results — результаты по узлам.
	Results []WarmupResult `json:"results"`
}
