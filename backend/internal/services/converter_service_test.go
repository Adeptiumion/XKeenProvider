package services

import (
	"context"
	"testing"

	"xkeen-provider/internal/components"
	"xkeen-provider/internal/models"
)

func TestConverterServiceImplConvertSubscription(t *testing.T) {
	svc := NewConverterService(
		components.NewSubscriptionConverter(),
		components.NewVlessConverter(""),
		"",
	)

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
}

func TestConverterServiceImplGarbage(t *testing.T) {
	svc := NewConverterService(
		components.NewSubscriptionConverter(),
		components.NewVlessConverter(""),
		"",
	)
	if _, err := svc.ConvertSubscription(context.Background(), "мусор"); err == nil {
		t.Error("ожидалась ошибка для мусора")
	}
}

func TestConverterServiceImplConvertLinkNegative(t *testing.T) {
	svc := NewConverterService(
		components.NewSubscriptionConverter(),
		components.NewVlessConverter(""),
		"",
	)
	if _, err := svc.ConvertLink(context.Background(), "trojan://password@example.com"); err == nil {
		t.Error("ожидалась ошибка для trojan-ссылки")
	}
}

func TestConverterServiceImplConvertJSONSubscription(t *testing.T) {
	svc := NewConverterService(
		components.NewSubscriptionConverter(),
		components.NewVlessConverter(""),
		"",
	)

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
	// JSON-путь обязан подставлять дефолтный тег, иначе routing не найдёт outbound.
	if tag := nodes[0].Outbound.Tag(); tag != models.ProxyTag {
		t.Errorf("ожидался тег %q, получен %q", models.ProxyTag, tag)
	}
}
