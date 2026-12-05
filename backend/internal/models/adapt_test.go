package models

import "testing"

// realityXHTTPOutbound — канонический Reality-узлы с транспортом xhttp.
func realityXHTTPOutbound() Outbound {
	return Outbound{
		"tag":      "vless-reality",
		"protocol": "vless",
		"settings": map[string]any{
			"vnext": []any{map[string]any{
				"address": "31.56.18.201",
				"port":    float64(443),
				"users": []any{map[string]any{
					"id":         "26a62cec-3476-4811-a67e-b86cb3ee718b",
					"encryption": "none",
					"flow":       "xtls-rprx-vision",
				}},
			}},
		},
		"streamSettings": map[string]any{
			"network":  "xhttp",
			"security": "reality",
			"realitySettings": map[string]any{
				"serverName":  "de2.wizardsos.uk",
				"fingerprint": "firefox",
				"publicKey":   "k",
				"shortId":     "s",
				"spiderX":     "/",
			},
			"xhttpSettings": map[string]any{"path": "/", "host": "de2.wizardsos.uk", "mode": "auto"},
		},
	}
}

// tlsInsecureOutbound — TLS-узел с allowInsecure.
func tlsInsecureOutbound() Outbound {
	return Outbound{
		"protocol": "vless",
		"streamSettings": map[string]any{
			"network":  "tcp",
			"security": "tls",
			"tlsSettings": map[string]any{
				"serverName":    "example.com",
				"allowInsecure": true,
			},
		},
	}
}

func TestAdaptOutboundXray26KeepsXHttp(t *testing.T) {
	out, problem := AdaptOutbound(realityXHTTPOutbound(), NewXrayVersion(26, 6, 27, "26.6.27"))
	if problem != "" {
		t.Fatalf("не ожидалась проблема на Xray 26: %s", problem)
	}
	stream := out.StreamSettings()
	if stream["network"] != "xhttp" {
		t.Errorf("ожидался транспорт xhttp, получен %v", stream["network"])
	}
	if _, ok := stream["xhttpSettings"]; !ok {
		t.Error("ожидались xhttpSettings на Xray 26")
	}
}

func TestAdaptOutboundXray25RenamesToSplithttp(t *testing.T) {
	out, problem := AdaptOutbound(realityXHTTPOutbound(), NewXrayVersion(24, 0, 0, "24.0.0"))
	if problem != "" {
		t.Fatalf("не ожидалась проблема: %s", problem)
	}
	stream := out.StreamSettings()
	if stream["network"] != "splithttp" {
		t.Errorf("ожидался транспорт splithttp, получен %v", stream["network"])
	}
	if _, ok := stream["splithttpSettings"]; !ok {
		t.Error("ожидались splithttpSettings на Xray 24")
	}
}

func TestAdaptOutboundRealityOnOldCoreIsProblem(t *testing.T) {
	_, problem := AdaptOutbound(realityXHTTPOutbound(), NewXrayVersion(1, 7, 5, "1.7.5"))
	if problem == "" {
		t.Fatal("ожидалась проблема Reality на Xray 1.7")
	}
}

// visionFlowOutbound — vless-узел без Reality, но с vision-флоу.
func visionFlowOutbound() Outbound {
	return Outbound{
		"protocol": "vless",
		"settings": map[string]any{
			"vnext": []any{map[string]any{
				"address": "h",
				"port":    float64(443),
				"users": []any{map[string]any{
					"id":         "u",
					"encryption": "none",
					"flow":       "xtls-rprx-vision",
				}},
			}},
		},
		"streamSettings": map[string]any{"network": "tcp", "security": "none"},
	}
}

func TestAdaptOutboundStripsVisionFlowOnOldCore(t *testing.T) {
	out, _ := AdaptOutbound(visionFlowOutbound(), NewXrayVersion(1, 6, 0, "1.6.0"))
	vnext := out.Settings()["vnext"].([]any)
	user := vnext[0].(map[string]any)["users"].([]any)[0].(map[string]any)
	if flow, _ := user["flow"].(string); flow != "" {
		t.Errorf("ожидался пустой flow на Xray 1.6, получен %q", flow)
	}
}

func TestAdaptOutboundKeepsVisionFlowOnModernCore(t *testing.T) {
	out, _ := AdaptOutbound(visionFlowOutbound(), NewXrayVersion(26, 0, 0, "26.0.0"))
	vnext := out.Settings()["vnext"].([]any)
	user := vnext[0].(map[string]any)["users"].([]any)[0].(map[string]any)
	if flow, _ := user["flow"].(string); flow != "xtls-rprx-vision" {
		t.Errorf("ожидался сохранённый flow на Xray 26, получен %q", flow)
	}
}

func TestAdaptOutboundXray26ReplacesAllowInsecure(t *testing.T) {
	out, _ := AdaptOutbound(tlsInsecureOutbound(), NewXrayVersion(26, 0, 0, "26.0.0"))
	tls := out.StreamSettings()["tlsSettings"].(map[string]any)
	if _, ok := tls["allowInsecure"]; ok {
		t.Error("allowInsecure должен быть удалён на Xray 26")
	}
	if v, _ := tls["verifyPeerCertByName"].(string); v != "example.com" {
		t.Errorf("ожидался verifyPeerCertByName=example.com, получен %q", v)
	}
}

func TestAdaptOutboundXray25KeepsAllowInsecure(t *testing.T) {
	out, _ := AdaptOutbound(tlsInsecureOutbound(), NewXrayVersion(25, 0, 0, "25.0.0"))
	tls := out.StreamSettings()["tlsSettings"].(map[string]any)
	if insecure, _ := tls["allowInsecure"].(bool); !insecure {
		t.Error("allowInsecure должен сохраниться на Xray 25")
	}
}
