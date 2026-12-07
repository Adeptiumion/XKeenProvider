package models

import "testing"

func TestParseXrayVersionPositive(t *testing.T) {
	v, ok := ParseXrayVersion("Xray 26.6.27 (Xray, Penetrates Everything.) Custom")
	if !ok {
		t.Fatal("ожидался успешный разбор версии")
	}
	if v.Raw != "26.6.27" {
		t.Errorf("ожидалась версия 26.6.27, получена %q", v.Raw)
	}
	if !v.Supported() {
		t.Error("26.6.27 должна считаться поддерживаемой")
	}
}

func TestParseXrayVersionNegative(t *testing.T) {
	if _, ok := ParseXrayVersion("какой-то мусор без версии"); ok {
		t.Error("не ожидался разбор из мусора")
	}
}

func TestXrayVersionUnsupported(t *testing.T) {
	v := XrayVersion{Raw: "26.5.0"}
	if v.Supported() {
		t.Error("26.5.0 не должна считаться поддерживаемой")
	}
}
