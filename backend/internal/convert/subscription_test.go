package convert

import (
	"encoding/base64"
	"testing"

	"xkeen-provider/internal/model"
)

func TestParseSubscriptionPlain(t *testing.T) {
	raw := "vless://a@1.1.1.1:443#Тест\ntrojan://b@2.2.2.2:443#Тест2\nvless://c@3.3.3.3:443#Тест3\n"
	nodes, err := ParseSubscription(raw, "")
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	// trojan-ссылка игнорируется, остаются два vless-узла.
	if len(nodes) != 2 {
		t.Fatalf("ожидались 2 узла, получено %d", len(nodes))
	}
}

func TestParseSubscriptionBase64(t *testing.T) {
	payload := "vless://a@1.1.1.1:443#Финляндия\nvless://b@2.2.2.2:443#Германия\n"
	raw := base64.StdEncoding.EncodeToString([]byte(payload))
	nodes, err := ParseSubscription(raw, "")
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if len(nodes) != 2 {
		t.Fatalf("ожидались 2 узла, получено %d", len(nodes))
	}
}

func TestParseSubscriptionDeduplicates(t *testing.T) {
	raw := "vless://a@1.1.1.1:443#А\nvless://a@1.1.1.1:443#Б\n"
	nodes, err := ParseSubscription(raw, "")
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if len(nodes) != 1 {
		t.Fatalf("ожидался 1 узел после дедупликации, получено %d", len(nodes))
	}
}

func TestParseSubscriptionEmpty(t *testing.T) {
	if _, err := ParseSubscription("", ""); err == nil {
		t.Error("ожидалась ошибка для пустой подписки")
	}
}

func TestParseSubscriptionGarbage(t *testing.T) {
	if _, err := ParseSubscription("совсем не подписка", ""); err == nil {
		t.Error("ожидалась ошибка для мусора")
	}
}

func TestParseSubscriptionJSON(t *testing.T) {
	raw := `[{"remarks":"🇫🇮 Финляндия #3","outbounds":[` +
		`{"protocol":"vless","tag":"normal","settings":{"vnext":[{"address":"31.56.18.201","port":443,"users":[{"id":"u","encryption":"none","flow":"xtls-rprx-vision"}]}]},"streamSettings":{"network":"tcp","security":"reality","realitySettings":{"serverName":"d.com"}}},` +
		`{"protocol":"freedom","tag":"direct"},{"protocol":"blackhole","tag":"block"}]}]`

	nodes, err := ParseSubscription(raw, "")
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
	if tag := nodes[0].Outbound.Tag(); tag != model.ProxyTag {
		t.Errorf("ожидался тег %q, получен %q", model.ProxyTag, tag)
	}
}
