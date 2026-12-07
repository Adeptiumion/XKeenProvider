package probe

import "testing"

func TestParsePingMSLinux(t *testing.T) {
	out := "64 bytes from 1.1.1.1: icmp_seq=1 ttl=55 time=23.5 ms\n" +
		"64 bytes from 1.1.1.1: icmp_seq=2 ttl=55 time=21.2 ms\n"
	ms, ok := ParsePingMS(out)
	if !ok {
		t.Fatal("ожидался успешный разбор пинга")
	}
	if ms != 21 {
		t.Errorf("ожидался минимальный пинг 21мс, получен %d", ms)
	}
}

func TestParsePingMSBusyBox(t *testing.T) {
	out := "64 bytes from 1.1.1.1: seq=0 ttl=55 time=18.7 ms\n"
	ms, ok := ParsePingMS(out)
	if !ok {
		t.Fatal("ожидался успешный разбор пинга")
	}
	if ms != 19 {
		t.Errorf("ожидался пинг 19мс, получен %d", ms)
	}
}

func TestParsePingMSNoReply(t *testing.T) {
	if _, ok := ParsePingMS("100% packet loss"); ok {
		t.Error("не ожидался разбор из потери пакетов")
	}
}

func TestResolveIPLiteral(t *testing.T) {
	if got := ResolveIP("1.2.3.4"); got != "1.2.3.4" {
		t.Errorf("ожидался IP-литерал 1.2.3.4, получен %q", got)
	}
}
