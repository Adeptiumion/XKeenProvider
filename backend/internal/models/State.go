package models

// State — состояние панели для UI.
type State struct {
	// Version — версия приложения (1.26.6.27).
	Version string `json:"version"`
	// Xray — поддерживаемая версия ядра Xray.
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
