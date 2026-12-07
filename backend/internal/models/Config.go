package models

// DefaultInterval — период авто-подбора по умолчанию, сек.
const DefaultInterval = 300

// MinInterval — нижняя граница периода авто-подбора, сек.
const MinInterval = 30

// Config — модель config.json (настройки панели без тяжёлых outbound'ов).
//
// Узлы не хранятся здесь целиком: сырые ссылки лежат в subscription.json,
// а outbound'ы пересобираются на каждом refresh.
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
