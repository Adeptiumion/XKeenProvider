package models

import "testing"

func TestSplitFlagFinnish(t *testing.T) {
	country, name := SplitFlag("🇫🇮 Финляндия #3")
	if country != "FI" {
		t.Errorf("ожидался код FI, получен %q", country)
	}
	if name != "Финляндия #3" {
		t.Errorf("ожидалось имя «Финляндия #3», получено %q", name)
	}
}

func TestSplitFlagRussian(t *testing.T) {
	country, name := SplitFlag("🇷🇺 Москва")
	if country != "RU" {
		t.Errorf("ожидался код RU, получен %q", country)
	}
	if name != "Москва" {
		t.Errorf("ожидалось имя «Москва», получено %q", name)
	}
}

func TestSplitFlagWithoutFlag(t *testing.T) {
	country, name := SplitFlag("Германия")
	if country != "" {
		t.Errorf("ожидался пустой код, получен %q", country)
	}
	if name != "Германия" {
		t.Errorf("ожидалось имя «Германия», получено %q", name)
	}
}

func TestSplitFlagStripsEmoji(t *testing.T) {
	country, name := SplitFlag("🇩🇪 ✈️ Berlin")
	if country != "DE" {
		t.Errorf("ожидался код DE, получен %q", country)
	}
	if name != "Berlin" {
		t.Errorf("ожидалось имя «Berlin», получено %q", name)
	}
}

func TestSplitFlagEmpty(t *testing.T) {
	country, name := SplitFlag("")
	if country != "" || name != "" {
		t.Errorf("ожидались пустые значения, получены %q/%q", country, name)
	}
}
