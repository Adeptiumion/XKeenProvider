package models

import "time"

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
