package models

import "strconv"

// Node — один прокси-узел.
type Node struct {
	// Name — имя для UI (уже без emoji-флага).
	Name string `json:"name"`
	// Country — ISO-код страны, извлечённый из флага (FI, DE, RU...).
	Country string `json:"country"`
	// Host — входной адрес (домен или IP).
	Host string `json:"host"`
	// Port — порт подключения.
	Port int `json:"port"`
	// Outbound — канонический (современный) outbound узла.
	Outbound Outbound `json:"outbound,omitempty"`
	// Key — уникальный ключ host:port.
	Key string `json:"key"`
	// IP — фактический адрес после TCP-подключения.
	IP string `json:"ip"`
	// Ping — последний TCP-пинг в мс (nil — не измерен).
	Ping *int `json:"ping"`
	// ExitIP — выходной IP через узел (микроподключение).
	ExitIP string `json:"exit_ip"`
	// ExitPing — пинг через туннель, мс (nil — не измерен).
	ExitPing *int `json:"exit_ms"`
	// Checked — микроподключение уже выполнялось.
	Checked bool `json:"checked"`
	// Problem — непусто, если узел несовместим с ядром.
	Problem string `json:"problem"`
}

// NewNode создаёт узел по имени, адресу и outbound'у.
func NewNode(name, host string, port int, outbound Outbound) Node {
	return Node{
		Name:     name,
		Host:     host,
		Port:     port,
		Outbound: outbound,
		Key:      host + ":" + strconv.Itoa(port),
	}
}

// IsReality сообщает, является ли узел Reality (такие приоритетнее
// при дедупликации).
func (n Node) IsReality() bool {
	stream, _ := n.Outbound["streamSettings"].(map[string]any)
	return stream["security"] == "reality"
}
