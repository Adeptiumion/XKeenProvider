package components

import (
	"testing"

	"xkeen-provider/internal/models"
)

// validVlessLink — корректная Reality-ссылка с русским именем.
const validVlessLink = "vless://26a62cec-3476-4811-a67e-b86cb3ee718b@31.56.18.201:443" +
	"?type=tcp&security=reality&pbk=pubkey&sid=short&fp=chrome&sni=de2.wizardsos.uk&spx=/" +
	"&flow=xtls-rprx-vision#Финляндия #3"

func TestParseLinkVlessReality(t *testing.T) {
	node, err := parseLink(validVlessLink, "")
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if node.Name != "Финляндия #3" {
		t.Errorf("ожидалось имя «Финляндия #3», получено %q", node.Name)
	}
	if node.Host != "31.56.18.201" || node.Port != 443 {
		t.Errorf("неверный адрес: %s:%d", node.Host, node.Port)
	}
	if node.Outbound.Protocol() != "vless" {
		t.Errorf("ожидался протокол vless, получен %q", node.Outbound.Protocol())
	}
	if node.Outbound.Tag() != models.ProxyTag {
		t.Errorf("ожидался тег %q, получен %q", models.ProxyTag, node.Outbound.Tag())
	}
	stream := node.Outbound.StreamSettings()
	if stream["security"] != "reality" {
		t.Errorf("ожидался security=reality, получен %v", stream["security"])
	}
}

func TestParseLinkXhttpTransport(t *testing.T) {
	link := "vless://uuid@example.com:443?type=xhttp&security=tls&sni=example.com&path=/ws#Тест"
	node, err := parseLink(link, "tag")
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	stream := node.Outbound.StreamSettings()
	if stream["network"] != "xhttp" {
		t.Errorf("ожидался канонический xhttp, получен %v", stream["network"])
	}
	if _, ok := stream["xhttpSettings"]; !ok {
		t.Error("ожидались xhttpSettings")
	}
}

func TestParseLinkRejectsTrojan(t *testing.T) {
	// Поддерживается только VLESS — trojan-ссылка должна быть отклонена.
	if _, err := parseLink("trojan://password@example.com:443#Тест", "tag"); err == nil {
		t.Error("ожидалась ошибка для trojan-ссылки")
	}
}

func TestParseLinkUnsupportedScheme(t *testing.T) {
	if _, err := parseLink("https://example.com", "tag"); err == nil {
		t.Error("ожидалась ошибка для http-ссылки")
	}
}

func TestParseLinkMissingHost(t *testing.T) {
	if _, err := parseLink("vless://uuid@", "tag"); err == nil {
		t.Error("ожидалась ошибка для ссылки без хоста")
	}
}

func TestParseLinkGarbage(t *testing.T) {
	if _, err := parseLink("просто мусор", "tag"); err == nil {
		t.Error("ожидалась ошибка для мусора")
	}
}
