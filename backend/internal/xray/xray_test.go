package xray

import "testing"

func TestParseVersionPositive(t *testing.T) {
	v, ok := parseVersion("Xray 26.6.27 (Xray, Penetrates Everything.) Custom")
	if !ok {
		t.Fatal("ожидался успешный разбор версии")
	}
	if v != "26.6.27" {
		t.Errorf("ожидалась версия 26.6.27, получена %q", v)
	}
}

func TestParseVersionNegative(t *testing.T) {
	if _, ok := parseVersion("какой-то мусор без версии"); ok {
		t.Error("не ожидался разбор из мусора")
	}
}
