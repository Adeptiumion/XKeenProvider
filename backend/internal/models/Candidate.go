package models

// Candidate — узел-кандидат при смене хоста в журнале проверок.
type Candidate struct {
	// Name — имя узла.
	Name string `json:"name"`
	// Host — адрес узла.
	Host string `json:"host"`
	// IP — реальный (выходной) адрес узла.
	IP string `json:"ip"`
	// Ping — ICMP-пинг, мс.
	Ping *int `json:"ping"`
}
