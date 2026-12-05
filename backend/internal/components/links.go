package components

import (
	"encoding/base64"
	"net/url"
	"strings"
)

// extractPlainLinks достаёт строки vless:// и trojan:// из текста.
func extractPlainLinks(text string) []string {
	var links []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if strings.HasPrefix(line, "vless://") || strings.HasPrefix(line, "trojan://") {
			links = append(links, line)
		}
	}
	return links
}

// dedupeLinks убирает дубли по host:port.
func dedupeLinks(links []string) []string {
	seen := make(map[string]bool)
	out := make([]string, 0, len(links))
	for _, link := range links {
		u, err := url.Parse(link)
		if err != nil {
			continue
		}
		port := u.Port()
		if port == "" {
			port = "443"
		}
		key := u.Hostname() + ":" + port
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, link)
	}
	return out
}

// decodeBase64 декодирует base64 в двух вариантах (обычный и url-safe).
//
// Пробелы и переносы удаляются: панели часто отдают base64 с переносами.
func decodeBase64(text string) string {
	compact := strings.Join(strings.Fields(text), "")
	if compact == "" {
		return ""
	}
	padding := strings.Repeat("=", (4-len(compact)%4)%4)
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.URLEncoding} {
		if b, err := enc.DecodeString(compact + padding); err == nil {
			return string(b)
		}
	}
	return ""
}
