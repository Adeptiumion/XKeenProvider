package netstat

import (
	"context"
	"net"
	"testing"

	"xkeen-provider/internal/model"
)

func TestPingManyParallel(t *testing.T) {
	s := New("")
	s.dial = func(_ context.Context, _, _ string) (net.Conn, error) {
		a, b := net.Pipe()
		_ = b.Close()
		return a, nil
	}

	nodes := []model.Node{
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
	}
}

func TestPingManyUnreachable(t *testing.T) {
	s := New("")
	s.dial = func(_ context.Context, _, _ string) (net.Conn, error) {
		return nil, net.ErrClosed
	}

	nodes := []model.Node{{Host: "10.255.255.1", Port: 443}}
	stats := s.PingMany(context.Background(), nodes)
	if len(stats) != 1 {
		t.Fatalf("ожидался 1 результат, получено %d", len(stats))
	}
	if stats[0].Ping != nil {
		t.Errorf("ожидался nil-пинг для недостижимого узла, получен %d", *stats[0].Ping)
	}
}
