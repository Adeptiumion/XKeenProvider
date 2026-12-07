// Package probe содержит функции микроподключения (определение реального
// адреса) и разбора ICMP-пинга.
package probe

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"math"
	"net"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// exitIPTarget — сервис определения выходного IP.
const exitIPTarget = "api.ipify.org"

// exitIPRe — IPv4-адрес в теле ответа.
var exitIPRe = regexp.MustCompile(`\b(\d{1,3}(?:\.\d{1,3}){3})\b`)

// pingTimeRe — разбор времени ответа в выводе `ping` (Linux/BusyBox).
var pingTimeRe = regexp.MustCompile(`time[=<]\s*([0-9.]+)\s*ms`)

// FreePort — свободный локальный порт для временного SOCKS-инбаунда.
func FreePort() int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// WaitPort ждёт, пока порт начнёт принимать соединения.
func WaitPort(ctx context.Context, port int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		var d net.Dialer
		conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
		if err == nil {
			_ = conn.Close()
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(100 * time.Millisecond):
		}
	}
	return false
}

// FetchExitIP выполняет SOCKS5 CONNECT + TLS + GET / к сервису определения IP.
func FetchExitIP(port int, timeout time.Duration) (string, error) {
	conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), timeout)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))

	// Приветствие SOCKS5 без авторизации.
	if _, err := conn.Write([]byte{0x05, 0x01, 0x00}); err != nil {
		return "", err
	}
	resp := make([]byte, 2)
	if _, err := io.ReadFull(conn, resp); err != nil || resp[0] != 0x05 || resp[1] != 0x00 {
		return "", fmt.Errorf("SOCKS5: неожиданный ответ на приветствие")
	}

	// CONNECT по доменному имени (ATYP=3).
	host := exitIPTarget
	req := append([]byte{0x05, 0x01, 0x00, 0x03, byte(len(host))}, []byte(host)...)
	req = append(req, byte(443>>8), byte(443&0xFF))
	if _, err := conn.Write(req); err != nil {
		return "", err
	}
	head := make([]byte, 4)
	if _, err := io.ReadFull(conn, head); err != nil || head[1] != 0 {
		return "", fmt.Errorf("SOCKS5: CONNECT отклонён")
	}
	if err := skipSocksAddr(conn, head[3]); err != nil {
		return "", err
	}
	if _, err := io.CopyN(io.Discard, conn, 2); err != nil { // BND.PORT
		return "", err
	}

	// TLS поверх готового туннеля; CA на роутере может отсутствовать.
	tlsConn := tls.Client(conn, &tls.Config{InsecureSkipVerify: true, ServerName: host}) //nolint:gosec
	if err := tlsConn.Handshake(); err != nil {
		return "", err
	}
	httpReq := "GET / HTTP/1.1\r\nHost: " + host + "\r\nConnection: close\r\n\r\n"
	if _, err := tlsConn.Write([]byte(httpReq)); err != nil {
		return "", err
	}
	body, err := io.ReadAll(tlsConn)
	if err != nil {
		return "", err
	}
	if idx := strings.Index(string(body), "\r\n\r\n"); idx >= 0 {
		body = body[idx+4:]
	}
	m := exitIPRe.Find(body)
	if m == nil {
		return "", nil
	}
	return string(m), nil
}

// skipSocksAddr пропускает BND.ADDR в ответе SOCKS5.
func skipSocksAddr(conn net.Conn, atyp byte) error {
	switch atyp {
	case 0x01: // IPv4
		_, err := io.CopyN(io.Discard, conn, 4)
		return err
	case 0x03: // домен
		lenb := make([]byte, 1)
		if _, err := io.ReadFull(conn, lenb); err != nil {
			return err
		}
		_, err := io.CopyN(io.Discard, conn, int64(lenb[0]))
		return err
	case 0x04: // IPv6
		_, err := io.CopyN(io.Discard, conn, 16)
		return err
	default:
		return fmt.Errorf("SOCKS5: неизвестный ATYP %d", atyp)
	}
}

// ParsePingMS извлекает лучший (минимальный) пинг в мс из вывода `ping`.
//
// Возвращает (ms, ok); ok == false, если ни одного ответа не найдено.
func ParsePingMS(output string) (int, bool) {
	matches := pingTimeRe.FindAllStringSubmatch(output, -1)
	if len(matches) == 0 {
		return 0, false
	}
	best := math.Inf(1)
	for _, m := range matches {
		f, err := strconv.ParseFloat(m[1], 64)
		if err != nil {
			continue
		}
		if f < best {
			best = f
		}
	}
	if best == math.Inf(1) {
		return 0, false
	}
	return int(math.Round(best)), true
}
