package models

// State — состояние панели для UI.
type State struct {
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
	// Warming — идёт ли прогрев/обновление подписки (UI скрывает панель).
	Warming bool `json:"warming"`
	// XrayVersion — строка версии ядра.
	XrayVersion string `json:"xray_version"`
	// XrayTransport — актуальный транспорт: xhttp или splithttp.
	XrayTransport string `json:"xray_transport"`
}
