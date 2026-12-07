package services

import (
	"context"
	"errors"
	"testing"

	"xkeen-provider/internal/models"
)

func TestNetStatsServiceImplCheckManyParallel(t *testing.T) {
	s := NewNetStatsService()
	s.probe = func(_ context.Context, _ models.Outbound) (string, error) {
		return "1.1.1.1", nil
	}
	s.run = func(_ context.Context, _ string, _ ...string) ([]byte, error) {
		return []byte("64 bytes from 1.1.1.1: seq=0 ttl=55 time=23.5 ms\n"), nil
	}

	nodes := []models.Node{
		{Host: "a.example", Port: 443},
		{Host: "b.example", Port: 443},
		{Host: "c.example", Port: 443},
	}
	stats := s.CheckMany(context.Background(), nodes)
	if len(stats) != 3 {
		t.Fatalf("ожидались 3 результата, получено %d", len(stats))
	}
	for i := range stats {
		if stats[i].RealIP != "1.1.1.1" {
			t.Errorf("узел %d: ожидался реальный IP 1.1.1.1, получен %q", i, stats[i].RealIP)
		}
		if stats[i].Ping == nil {
			t.Errorf("узел %d: ожидался пинг", i)
		}
	}
}

func TestNetStatsServiceImplCheckManyProbeFails(t *testing.T) {
	s := NewNetStatsService()
	s.probe = func(_ context.Context, _ models.Outbound) (string, error) {
		return "", errors.New("узел не пропускает трафик")
	}
	s.run = func(_ context.Context, _ string, _ ...string) ([]byte, error) {
		return nil, errors.New("100% packet loss")
	}

	nodes := []models.Node{{Host: "dead.example", Port: 443}}
	stats := s.CheckMany(context.Background(), nodes)
	if len(stats) != 1 {
		t.Fatalf("ожидался 1 результат, получено %d", len(stats))
	}
	if stats[0].RealIP != "" {
		t.Errorf("ожидался пустой реальный IP, получен %q", stats[0].RealIP)
	}
	if stats[0].Ping != nil {
		t.Errorf("ожидался nil-пинг, получен %d", *stats[0].Ping)
	}
}
