package models

import "strconv"

// Node — один VLESS-узел подписки.
type Node struct {
	// Name — имя для UI (уже без emoji-флага).
	Name string `json:"name"`
	// Country — ISO-код страны, извлечённый из флага (FI, DE, RU...).
	Country string `json:"country"`
	// Host — входной адрес (домен или IP).
	Host string `json:"host"`
	// Port — порт подключения.
	Port int `json:"port"`
	// Outbound — готовый outbound узла; в UI не отдаётся.
	Outbound Outbound `json:"-"`
	// Key — уникальный ключ host:port.
	Key string `json:"key"`
	// IP — фактический адрес после разрешения DNS.
	IP string `json:"ip"`
	// Ping — последний ICMP-пинг в мс (nil — не измерен/не ответил).
	Ping *int `json:"ping"`
	// Checked — пинг уже выполнялся.
	Checked bool `json:"checked"`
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

// IsReality сообщает, является ли узел Reality (такие приоритетнее при
// дедупликации).
func (n Node) IsReality() bool {
	stream, _ := n.Outbound["streamSettings"].(map[string]any)
	return stream["security"] == "reality"
}
