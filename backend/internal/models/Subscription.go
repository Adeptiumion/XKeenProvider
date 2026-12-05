package models

import "time"

// Subscription — сущность подписки.
//
// Хранит массив vless/trojan-ссылок, из которых на каждом refresh заново
// собираются узлы. На файловой системе соответствует subscription.json.
type Subscription struct {
	// URL — источник подписки (URL или одиночная ссылка).
	URL string `json:"url"`
	// Links — массив строк вида "vless://..." / "trojan://...".
	Links []string `json:"links"`
	// Raw — сырой текст подписки (для JSON-конфигов, где нет ссылок).
	Raw string `json:"raw,omitempty"`
	// UpdatedAt — время последнего успешного обновления.
	UpdatedAt time.Time `json:"updated_at"`
}
