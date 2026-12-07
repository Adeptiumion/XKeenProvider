package netstat

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"xkeen-provider/internal/model"
	"xkeen-provider/pkg/logger"
)

// exitIPTarget — сервис определения выходного IP.
const exitIPTarget = "api.ipify.org"

// exitIPTimeout — таймаут микроподключения.
const exitIPTimeout = 10 * time.Second

// exitIPRe — IPv4-адрес в теле ответа.
var exitIPRe = regexp.MustCompile(`\b(\d{1,3}(?:\.\d{1,3}){3})\b`)

// ProbeExitIP проверяет узел реальным микроподключением: поднимает временный
// Xray с SOCKS-инбаундом, делает один HTTPS-запрос через SOCKS5 и убивает
// процесс. Основной xkeen и 04_outbounds.json не трогаются.
func (s *Service) ProbeExitIP(ctx context.Context, outbound model.Outbound) (model.NetStat, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	port := freePort()
	cfgPath := filepath.Join(os.TempDir(), fmt.Sprintf("xkprovider-exitip-%d-%d.json", os.Getpid(), port))
	payload := map[string]any{
		"log": map[string]any{"loglevel": "error"},
		"inbounds": []any{map[string]any{
			"tag":      "socks-in",
			"listen":   "127.0.0.1",
			"port":     port,
			"protocol": "socks",
			"settings": map[string]any{"auth": "noauth", "udp": false},
		}},
		"outbounds": []any{outbound},
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return model.NetStat{}, err
	}
	if err := os.WriteFile(cfgPath, data, 0o600); err != nil {
		return model.NetStat{}, err
	}

	cmd := exec.CommandContext(ctx, s.binary, "run", "-c", cfgPath)
	if err := cmd.Start(); err != nil {
		_ = os.Remove(cfgPath)
		return model.NetStat{}, err
	}
	defer func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
			_, _ = cmd.Process.Wait() // reaping, чтобы не оставались зомби-xray
		}
		_ = os.Remove(cfgPath)
	}()

	if !waitPort(ctx, port, 3*time.Second) {
		logger.Warn("exitip: временный Xray не поднял SOCKS-порт")
		return model.NetStat{}, fmt.Errorf("временный Xray не поднял SOCKS-порт")
	}

	start := time.Now()
	ip, err := fetchExitIP(port, exitIPTimeout)
	if err != nil {
		return model.NetStat{}, err
	}
	if ip == "" {
		return model.NetStat{}, fmt.Errorf("выходной IP не получен — узел не пропускает трафик")
	}
	ms := int(time.Since(start).Milliseconds())
	logger.Info("exitip: " + ip + " за " + strconv.Itoa(ms) + "мс")
	return model.NetStat{ExitIP: ip, ExitPing: intPtr(ms), Checked: true}, nil
}

// freePort — свободный локальный порт для временного SOCKS-инбаунда.
func freePort() int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// waitPort ждёт, пока порт начнёт принимать соединения.
func waitPort(ctx context.Context, port int, timeout time.Duration) bool {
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

// fetchExitIP выполняет SOCKS5 CONNECT + TLS + GET / к сервису определения IP.
func fetchExitIP(port int, timeout time.Duration) (string, error) {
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
