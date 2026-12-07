package models

import "time"

// WarmupEntry — запись журнала прогрева (один полный прогон по узлам).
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
