package models

import "testing"

func TestParseXrayVersionPositive(t *testing.T) {
	v, ok := ParseXrayVersion("Xray 26.6.27 (Xray, Penetrates Everything.) Custom")
	if !ok {
		t.Fatal("ожидался успешный разбор версии")
	}
	if v.Major != 26 || v.Minor != 6 || v.Patch != 27 {
		t.Errorf("неверная версия: %d.%d.%d", v.Major, v.Minor, v.Patch)
	}
	if !v.XHttp || !v.CertPinning {
		t.Error("Xray 26 должен поддерживать xhttp и пиннинг сертификата")
	}
}

func TestParseXrayVersionNegative(t *testing.T) {
	if _, ok := ParseXrayVersion("какой-то мусор без версии"); ok {
		t.Error("не ожидался разбор из мусора")
	}
}

func TestNewXrayVersionFeatures(t *testing.T) {
	cases := []struct {
		major, minor int
		reality      bool
		xhttp        bool
		pinning      bool
	}{
		{1, 6, false, false, false},
		{1, 8, true, false, false},
		{25, 0, true, true, false},
		{26, 0, true, true, true},
	}
	for _, c := range cases {
		v := NewXrayVersion(c.major, c.minor, 0, "test")
		if v.Reality != c.reality {
			t.Errorf("версия %d.%d: Reality=%v, ожидалось %v", c.major, c.minor, v.Reality, c.reality)
		}
		if v.XHttp != c.xhttp {
			t.Errorf("версия %d.%d: XHttp=%v, ожидалось %v", c.major, c.minor, v.XHttp, c.xhttp)
		}
		if v.CertPinning != c.pinning {
			t.Errorf("версия %d.%d: CertPinning=%v, ожидалось %v", c.major, c.minor, v.CertPinning, c.pinning)
		}
	}
}
