// Package model содержит сущности приложения: узел, outbound, конфиг,
// подписку, состояние панели и результаты измерений.
package model

import (
	"strconv"
	"time"
)

// Константы панели.
const (
	// ProxyTag — тег прокси-outbound'а, обязан совпадать с 05_routing.json.
	ProxyTag = "vless-reality"

	// DefaultInterval — период авто-подбора по умолчанию, сек.
	DefaultInterval = 300

	// MinInterval — нижняя граница периода авто-подбора, сек.
	MinInterval = 30
)

// Node — один VLESS-узел подписки.
type Node struct {
	// Name — имя для UI (уже без emoji-флага).
	Name string `json:"name"`
	// Country — ISO-код страны из флага (FI, DE, RU...).
	Country string `json:"country"`
	// Host — входной адрес (домен или IP).
	Host string `json:"host"`
	// Port — порт подключения.
	Port int `json:"port"`
	// Outbound — готовый outbound узла; в UI не отдаётся.
	Outbound Outbound `json:"-"`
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

// Outbound — outbound-объект конфига Xray. Представлен сырым JSON-объектом
// (map[string]any), чтобы сохранять произвольные поля протокола без ручного
// описания схемы.
type Outbound map[string]any

// Protocol возвращает протокол outbound'а.
func (o Outbound) Protocol() string {
	if s, ok := o["protocol"].(string); ok {
		return s
	}
	return ""
}

// Tag возвращает тег outbound'а.
func (o Outbound) Tag() string {
	if s, ok := o["tag"].(string); ok {
		return s
	}
	return ""
}

// Settings возвращает секцию settings (создаёт при отсутствии).
func (o Outbound) Settings() map[string]any {
	s, ok := o["settings"].(map[string]any)
	if !ok || s == nil {
		s = map[string]any{}
		o["settings"] = s
	}
	return s
}

// StreamSettings возвращает секцию streamSettings (создаёт при отсутствии).
func (o Outbound) StreamSettings() map[string]any {
	s, ok := o["streamSettings"].(map[string]any)
	if !ok || s == nil {
		s = map[string]any{}
		o["streamSettings"] = s
	}
	return s
}

// Endpoint возвращает адрес:порт из vnext (vless) или servers.
func (o Outbound) Endpoint() (string, int, bool) {
	settings, _ := o["settings"].(map[string]any)
	for _, container := range []string{"vnext", "servers"} {
		items, _ := settings[container].([]any)
		if len(items) == 0 {
			continue
		}
		first, _ := items[0].(map[string]any)
		addr, _ := first["address"].(string)
		if addr == "" {
			continue
		}
		port, _ := first["port"].(float64)
		return addr, int(port), true
	}
	return "", 0, false
}

// IsReality сообщает, является ли узел Reality (такие приоритетнее при
// дедупликации).
func (o Outbound) IsReality() bool {
	stream, _ := o["streamSettings"].(map[string]any)
	return stream["security"] == "reality"
}

// Clone возвращает глубокую копию outbound'а.
func (o Outbound) Clone() Outbound {
	return deepCopyMap(o)
}

// deepCopyMap — рекурсивная копия JSON-объекта.
func deepCopyMap(src map[string]any) map[string]any {
	if src == nil {
		return nil
	}
	dst := make(map[string]any, len(src))
	for k, v := range src {
		dst[k] = deepCopyValue(v)
	}
	return dst
}

// deepCopyValue — копия произвольного JSON-значения.
func deepCopyValue(v any) any {
	switch t := v.(type) {
	case map[string]any:
		return deepCopyMap(t)
	case []any:
		out := make([]any, len(t))
		for i := range t {
			out[i] = deepCopyValue(t[i])
		}
		return out
	default:
		return v
	}
}

// Config — модель config.json (настройки панели без тяжёлых outbound'ов).
type Config struct {
	// ConfigDir — каталог конфигов Xray (путь к 04_outbounds.json).
	ConfigDir string `json:"config_dir"`
	// Source — URL подписки или vless-ссылка.
	Source string `json:"source"`
	// Active — ключ активного узла (кэш; истина — 04_outbounds.json).
	Active string `json:"active"`
	// Auto — включён ли авто-подбор.
	Auto bool `json:"auto"`
	// Interval — период авто-подбора, сек.
	Interval int `json:"interval"`
	// Enabled — включён ли прокси.
	Enabled bool `json:"enabled"`
}

// NewConfig возвращает конфиг с разумными значениями по умолчанию.
func NewConfig() Config {
	return Config{Interval: DefaultInterval, Enabled: true}
}

// SanitizeInterval приводит период авто-подбора к допустимым границам.
func (c *Config) SanitizeInterval() {
	if c.Interval < MinInterval {
		c.Interval = MinInterval
	}
}

// Subscription — сущность подписки (соответствует subscription.json).
type Subscription struct {
	// URL — источник подписки (URL или одиночная ссылка).
	URL string `json:"url"`
	// Links — массив vless-ссылок.
	Links []string `json:"links"`
	// Raw — сырой текст подписки (для JSON-конфигов без ссылок).
	Raw string `json:"raw,omitempty"`
	// UpdatedAt — время последнего успешного обновления.
	UpdatedAt time.Time `json:"updated_at"`
}

// NetStat — статистика VPN-сервера: реальный адрес и реальный пинг.
type NetStat struct {
	// RealIP — фактический IP TCP-соединения.
	RealIP string `json:"real_ip"`
	// Ping — TCP-пинг в мс (nil — узел не ответил).
	Ping *int `json:"ping"`
	// ExitIP — выходной IP через узел.
	ExitIP string `json:"exit_ip"`
	// ExitPing — пинг через туннель, мс.
	ExitPing *int `json:"exit_ping"`
	// Checked — микроподключение выполнялось.
	Checked bool `json:"checked"`
	// Err — ошибка измерения (в JSON не попадает).
	Err error `json:"-"`
}

// State — состояние панели для UI.
type State struct {
	// Version — версия приложения (1.26.6.27).
	Version string `json:"version"`
	// Xray — поддерживаемая версия ядра.
	Xray string `json:"xray"`
	// XrayWarn — предупреждение, если установленное ядро не совпадает.
	XrayWarn string `json:"xray_warn"`
	// ConfigDir — каталог конфигов Xray.
	ConfigDir string `json:"config_dir"`
	// Source — источник подписки.
	Source string `json:"source"`
	// Nodes — узлы без тяжёлых outbound'ов.
	Nodes []Node `json:"nodes"`
	// Active — ключ активного узла.
	Active string `json:"active"`
	// Auto — включён ли авто-подбор.
	Auto bool `json:"auto"`
	// Interval — период авто-подбора, сек.
	Interval int `json:"interval"`
	// Enabled — включён ли прокси.
	Enabled bool `json:"enabled"`
	// Running — запущен ли процесс Xray.
	Running bool `json:"running"`
	// Warming — идёт ли прогрев/обновление подписки.
	Warming bool `json:"warming"`
}
