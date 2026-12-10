// Package configs содержит структуры, описывающие JSON-конфиги приложения
// (config.json и subscription.json).
package configs

// Значения по умолчанию для конфига приложения.
const (
	// DefaultAppVersion — версия приложения по умолчанию (2.26.6.27).
	DefaultAppVersion = "2.26.6.27"
	// DefaultInterval — период авто-подбора по умолчанию, сек.
	DefaultInterval = 300
	// MinInterval — нижняя граница периода авто-подбора, сек.
	MinInterval = 30
)

// Config — модель config.json (настройки панели без тяжёлых outbound'ов).
//
// Узлы не хранятся здесь целиком: сырые ссылки лежат в subscription.json,
// а outbound'ы пересобираются на каждом refresh.
type Config struct {
	// Version — версия приложения (2.26.6.27).
	Version string `json:"version"`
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
	return Config{Version: DefaultAppVersion, Interval: DefaultInterval, Enabled: true}
}

// SanitizeInterval приводит период авто-подбора к допустимым границам.
func (c *Config) SanitizeInterval() {
	if c.Interval < MinInterval {
		c.Interval = MinInterval
	}
}

// EffectiveVersion возвращает версию приложения, подставляя значение по
// умолчанию, если поле пустое (например, конфиг создан старой версией).
func (c *Config) EffectiveVersion() string {
	if c.Version == "" {
		return DefaultAppVersion
	}
	return c.Version
}
