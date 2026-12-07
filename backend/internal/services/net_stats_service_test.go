package services

import (
	"context"
	"errors"
	"testing"

	"xkeen-provider/internal/models"
)

func TestNetStatsServiceImplProbeExitIP(t *testing.T) {
	s := NewNetStatsService()
	s.probe = func(_ context.Context, _ models.Outbound) (string, error) {
		return "1.1.1.1", nil
	}

	ip, err := s.ProbeExitIP(context.Background(), models.Outbound{})
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if ip != "1.1.1.1" {
		t.Errorf("ожидался IP 1.1.1.1, получен %q", ip)
	}
}

func TestNetStatsServiceImplProbeExitIPFails(t *testing.T) {
	s := NewNetStatsService()
	s.probe = func(_ context.Context, _ models.Outbound) (string, error) {
		return "", errors.New("узел не пропускает трафик")
	}

	if _, err := s.ProbeExitIP(context.Background(), models.Outbound{}); err == nil {
		t.Error("ожидалась ошибка микроподключения")
	}
}

func TestNetStatsServiceImplPing(t *testing.T) {
	s := NewNetStatsService()
	s.run = func(_ context.Context, _ string, _ ...string) ([]byte, error) {
		return []byte("64 bytes from 1.1.1.1: seq=0 ttl=55 time=23.5 ms\n"), nil
	}

	ms, err := s.Ping(context.Background(), "1.1.1.1")
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if ms != 24 {
		t.Errorf("ожидался пинг 24мс, получен %d", ms)
	}
}

func TestNetStatsServiceImplPingFails(t *testing.T) {
	s := NewNetStatsService()
	s.run = func(_ context.Context, _ string, _ ...string) ([]byte, error) {
		return nil, errors.New("100% packet loss")
	}

	if _, err := s.Ping(context.Background(), "10.255.255.1"); err == nil {
		t.Error("ожидалась ошибка пинга")
	}
}
