package models

import "fmt"

// AdaptOutbound адаптирует канонический outbound под ядро, выбрав нужный
// адаптер по версии Xray. Возвращает (outbound, problem); пустой problem
// означает, что узел совместим.
func AdaptOutbound(outbound Outbound, v XrayVersion) (Outbound, string) {
	if v.CertPinning {
		return NewXray26OutboundsCfg(v).Adapt(outbound)
	}
	if v.XHttp {
		return NewXray25OutboundsCfg(v).Adapt(outbound)
	}
	return NewXray18OutboundsCfg(v).Adapt(outbound)
}

// adaptOutbound адаптирует канонический outbound под ядро (порт
// OutboundCompat.adapt из Python-версии).
func adaptOutbound(outbound Outbound, v XrayVersion) (Outbound, string) {
	result := outbound.Clone()
	stream, _ := result["streamSettings"].(map[string]any)
	if stream == nil {
		return result, ""
	}

	// 1) Reality требует Xray >= 1.8.0.
	if stream["security"] == "reality" && !v.Reality {
		return result, fmt.Sprintf("Reality требует Xray >= 1.8.0 (установлено %s)", v.Raw)
	}

	// 2) Переименование транспорта splithttp <-> xhttp.
	network, _ := stream["network"].(string)
	if network == "xhttp" || network == "splithttp" {
		wanted := "splithttp"
		if v.XHttp {
			wanted = "xhttp"
		}
		stream["network"] = wanted
		settings := map[string]any{}
		for _, key := range []string{"xhttpSettings", "splithttpSettings"} {
			if candidate, ok := stream[key].(map[string]any); ok {
				settings = candidate
				delete(stream, key)
				break
			}
		}
		stream[wanted+"Settings"] = settings
	}

	// 3) TLS: allowInsecure против пиннинга сертификата.
	if stream["security"] == "tls" {
		tls, _ := stream["tlsSettings"].(map[string]any)
		if tls == nil {
			tls = map[string]any{}
			stream["tlsSettings"] = tls
		}
		if insecure, _ := tls["allowInsecure"].(bool); insecure && !v.AllowInsecure {
			delete(tls, "allowInsecure")
			if v.CertPinning {
				if sn, _ := tls["serverName"].(string); sn != "" {
					tls["verifyPeerCertByName"] = sn
				}
			}
		}
		if !v.CertPinning {
			delete(tls, "pinnedPeerCertSha256")
			delete(tls, "verifyPeerCertByName")
		}
	}

	// 4) Vision-флоу старые ядра не понимают — очищаем flow.
	if !v.Vision {
		clearVisionFlow(result)
	}

	return result, ""
}

// clearVisionFlow очищает flow у всех VLESS-пользователей outbound'а.
func clearVisionFlow(outbound Outbound) {
	settings, _ := outbound["settings"].(map[string]any)
	vnext, _ := settings["vnext"].([]any)
	for _, item := range vnext {
		entry, _ := item.(map[string]any)
		users, _ := entry["users"].([]any)
		for _, u := range users {
			if user, ok := u.(map[string]any); ok {
				if flow, _ := user["flow"].(string); len(flow) >= 5 && flow[:5] == "xtls-" {
					user["flow"] = ""
				}
			}
		}
	}
}
