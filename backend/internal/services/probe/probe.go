// Package probe содержит функции простого ICMP-пинга серверов.
package probe

import (
	"math"
	"net"
	"regexp"
	"strconv"
)

// pingTimeRe — разбор времени ответа в выводе `ping` (Linux/BusyBox).
var pingTimeRe = regexp.MustCompile(`time[=<]\s*([0-9.]+)\s*ms`)

// ResolveIP возвращает IP-адрес сервера: если host уже IP — его же, иначе
// разрешает DNS и предпочитает IPv4. Используется как запасной вариант,
// когда реальный IP не удалось получить соединением.
func ResolveIP(host string) string {
	if ip := net.ParseIP(host); ip != nil {
		return host
	}
	ips, err := net.LookupIP(host)
	if err != nil || len(ips) == 0 {
		return ""
	}
	for _, ip := range ips {
		if v4 := ip.To4(); v4 != nil {
			return v4.String()
		}
	}
	return ips[0].String()
}

// RemoteIP возвращает IP-адрес удалённой стороны соединения (getpeername) —
// это и есть реальный адрес, на который установилось соединение.
func RemoteIP(conn net.Conn) string {
	if addr, ok := conn.RemoteAddr().(*net.TCPAddr); ok {
		return addr.IP.String()
	}
	host, _, err := net.SplitHostPort(conn.RemoteAddr().String())
	if err != nil {
		return ""
	}
	return host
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
