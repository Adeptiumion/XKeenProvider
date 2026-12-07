package convert

import "testing"

func TestSplitFlagFinnish(t *testing.T) {
	country, name := splitFlag("🇫🇮 Финляндия #3")
	if country != "FI" {
		t.Errorf("ожидался код FI, получен %q", country)
	}
	if name != "Финляндия #3" {
		t.Errorf("ожидалось имя «Финляндия #3», получено %q", name)
	}
}

func TestSplitFlagWithoutFlag(t *testing.T) {
	country, name := splitFlag("Германия")
	if country != "" {
		t.Errorf("ожидался пустой код, получен %q", country)
	}
	if name != "Германия" {
		t.Errorf("ожидалось имя «Германия», получено %q", name)
	}
}

func TestSplitFlagEmpty(t *testing.T) {
	country, name := splitFlag("")
	if country != "" || name != "" {
		t.Errorf("ожидались пустые значения, получены %q/%q", country, name)
	}
}
