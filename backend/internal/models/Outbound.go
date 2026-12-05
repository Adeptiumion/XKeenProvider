package models

// Outbound — outbound-объект конфига Xray.
//
// Представлен как сырой JSON-объект (map[string]any), чтобы сохранять
// произвольные поля протоколов (mux, finalmask, tcpSettings и т.п.) без
// ручного описания каждой версии схемы. Работа идёт через методы ниже.
type Outbound map[string]any

// Protocol возвращает протокол outbound'а (vless/trojan/vmess/...).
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

// Endpoint возвращает адрес:порт из vnext (vless/vmess) или servers (trojan/ss).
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

// Clone возвращает глубокую копию outbound'а.
func (o Outbound) Clone() Outbound {
	return deepCopyMap(o)
}
