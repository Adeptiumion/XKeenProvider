package services

import (
	"context"
	"testing"

	"xkeen-provider/internal/components"
	"xkeen-provider/internal/models"
)

// fakeVersionDetector — детектор версии с фиксированным значением.
type fakeVersionDetector struct{ v models.XrayVersion }

func (f fakeVersionDetector) Detect(context.Context) (models.XrayVersion, error) {
	return f.v, nil
}

func TestConverterServiceImplConvertSubscription(t *testing.T) {
	detector := fakeVersionDetector{v: models.NewXrayVersion(26, 6, 27, "26.6.27")}
	svc := NewConverterService(detector, components.NewSubscriptionConverter(), "")

	raw := "vless://26a62cec-3476-4811-a67e-b86cb3ee718b@31.56.18.201:443" +
		"?type=tcp&security=reality&pbk=k&sid=s&sni=de2.wizardsos.uk#🇫🇮 Финляндия #3"
	nodes, err := svc.ConvertSubscription(context.Background(), raw)
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if len(nodes) != 1 {
		t.Fatalf("ожидался 1 узел, получено %d", len(nodes))
	}
	node := nodes[0]
	if node.Name != "Финляндия #3" {
		t.Errorf("ожидалось имя «Финляндия #3», получено %q", node.Name)
	}
	if node.Country != "FI" {
		t.Errorf("ожидалась страна FI, получена %q", node.Country)
	}
	if node.Problem != "" {
		t.Errorf("не ожидалась проблема на Xray 26, получена %q", node.Problem)
	}
}

func TestConverterServiceImplMarksIncompatible(t *testing.T) {
	// Xray 1.7 не умеет Reality — узел должен быть помечен.
	detector := fakeVersionDetector{v: models.NewXrayVersion(1, 7, 0, "1.7.0")}
	svc := NewConverterService(detector, components.NewSubscriptionConverter(), "")

	raw := "vless://uuid@31.56.18.201:443?type=tcp&security=reality&pbk=k&sid=s&sni=d.com#Тест"
	nodes, err := svc.ConvertSubscription(context.Background(), raw)
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if len(nodes) != 1 || nodes[0].Problem == "" {
		t.Fatal("ожидалась пометка несовместимого Reality-узла на Xray 1.7")
	}
}

func TestConverterServiceImplGarbage(t *testing.T) {
	detector := fakeVersionDetector{v: models.NewXrayVersion(26, 0, 0, "26.0.0")}
	svc := NewConverterService(detector, components.NewSubscriptionConverter(), "")
	if _, err := svc.ConvertSubscription(context.Background(), "мусор"); err == nil {
		t.Error("ожидалась ошибка для мусора")
	}
}

func TestConverterServiceImplConvertLinkNegative(t *testing.T) {
	detector := fakeVersionDetector{v: models.NewXrayVersion(26, 0, 0, "26.0.0")}
	svc := NewConverterService(detector, components.NewSubscriptionConverter(), "")
	if _, err := svc.ConvertLink(context.Background(), "https://example.com"); err == nil {
		t.Error("ожидалась ошибка для http-ссылки")
	}
}

func TestConverterServiceImplConvertJSONSubscription(t *testing.T) {
	detector := fakeVersionDetector{v: models.NewXrayVersion(26, 6, 27, "26.6.27")}
	svc := NewConverterService(detector, components.NewSubscriptionConverter(), "")

	// JSON-конфиг панели (как отдаёт Wizard VPN): массив конфигов,
	// у каждого remarks + outbounds (первый прокси-outbound берётся).
	raw := `[{"remarks":"🇫🇮 Финляндия #3","outbounds":[` +
		`{"protocol":"vless","tag":"normal","settings":{"vnext":[{"address":"31.56.18.201","port":443,"users":[{"id":"u","encryption":"none","flow":"xtls-rprx-vision"}]}]},"streamSettings":{"network":"tcp","security":"reality","realitySettings":{"serverName":"d.com"}}},` +
		`{"protocol":"freedom","tag":"direct"},{"protocol":"blackhole","tag":"block"}]}]`

	nodes, err := svc.ConvertSubscription(context.Background(), raw)
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if len(nodes) != 1 {
		t.Fatalf("ожидался 1 узел, получено %d", len(nodes))
	}
	if nodes[0].Name != "Финляндия #3" {
		t.Errorf("ожидалось имя «Финляндия #3», получено %q", nodes[0].Name)
	}
	if nodes[0].Country != "FI" {
		t.Errorf("ожидалась страна FI, получена %q", nodes[0].Country)
	}
	if nodes[0].Host != "31.56.18.201" {
		t.Errorf("ожидался host 31.56.18.201, получен %q", nodes[0].Host)
	}
	// JSON-путь обязан подставлять дефолтный тег (vless-reality), иначе
	// 05_routing.json не найдёт outbound и xray упадёт.
	if tag := nodes[0].Outbound.Tag(); tag != models.ProxyTag {
		t.Errorf("ожидался тег %q, получен %q", models.ProxyTag, tag)
	}
}
