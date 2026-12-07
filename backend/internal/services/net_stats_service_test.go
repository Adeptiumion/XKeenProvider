package services

import (
	"context"
	"errors"
	"net"
	"testing"

	"xkeen-provider/internal/models"
)

func TestNetStatsServiceImplPingManyParallel(t *testing.T) {
	s := NewNetStatsService()
	s.dial = func(_ context.Context, _, _ string) (net.Conn, error) {
		a, b := net.Pipe()
		_ = b.Close()
		return a, nil
	}
	s.run = func(_ context.Context, _ string, _ ...string) ([]byte, error) {
		return []byte("64 bytes from 1.1.1.1: seq=0 ttl=55 time=23.5 ms\n"), nil
	}

	nodes := []models.Node{
		{Host: "1.1.1.1", Port: 443},
		{Host: "2.2.2.2", Port: 443},
		{Host: "3.3.3.3", Port: 443},
	}
	stats := s.PingMany(context.Background(), nodes)
	if len(stats) != 3 {
		t.Fatalf("ожидались 3 результата, получено %d", len(stats))
	}
	for i := range stats {
		if stats[i].Ping == nil {
			t.Errorf("узел %d: ожидался пинг", i)
		}
		if stats[i].RealIP != nodes[i].Host {
			t.Errorf("узел %d: ожидался IP %q, получен %q", i, nodes[i].Host, stats[i].RealIP)
		}
	}
}

func TestNetStatsServiceImplPingManyUnreachable(t *testing.T) {
	s := NewNetStatsService()
	s.dial = func(_ context.Context, _, _ string) (net.Conn, error) {
		return nil, net.ErrClosed
	}
	s.run = func(_ context.Context, _ string, _ ...string) ([]byte, error) {
		return nil, errors.New("100% packet loss")
	}

	nodes := []models.Node{{Host: "10.255.255.1", Port: 443}}
	stats := s.PingMany(context.Background(), nodes)
	if len(stats) != 1 {
		t.Fatalf("ожидался 1 результат, получено %d", len(stats))
	}
	if stats[0].Ping != nil {
		t.Errorf("ожидался nil-пинг для недостижимого узла, получен %d", *stats[0].Ping)
	}
	if stats[0].RealIP != "10.255.255.1" {
		t.Errorf("ожидался реальный IP 10.255.255.1, получен %q", stats[0].RealIP)
	}
}
