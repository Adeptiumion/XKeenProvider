package models

// Candidate — узел-кандидат при смене хоста в журнале проверок.
type Candidate struct {
	// Name — имя узла.
	Name string `json:"name"`
	// Host — адрес узла.
	Host string `json:"host"`
	// IP — фактический IP TCP-соединения.
	IP string `json:"ip"`
	// Ping — TCP-пинг, мс.
	Ping *int `json:"ping"`
	// Exit — пинг через туннель, мс.
	Exit *int `json:"exit_ms"`
}
