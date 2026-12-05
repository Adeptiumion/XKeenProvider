package models

import "strings"

// SplitFlag извлекает ISO-код страны из emoji-флага в начале имени и
// очищает имя от эмодзи.
//
// Пример: "🇫🇮 Финляндия #3" → ("FI", "Финляндия #3").
func SplitFlag(name string) (string, string) {
	text := strings.TrimSpace(name)
	if text == "" {
		return "", ""
	}
	runes := []rune(text)
	country := ""
	if len(runes) >= 2 && isRegionalIndicator(runes[0]) && isRegionalIndicator(runes[1]) {
		// Региональные индикаторы U+1F1E6..U+1F1FF → A..Z.
		country = string([]rune{
			rune(runes[0] - 0x1F1E6 + 'A'),
			rune(runes[1] - 0x1F1E6 + 'A'),
		})
		runes = runes[2:]
	}
	cleaned := strings.Join(strings.Fields(stripEmoji(string(runes))), " ")
	if cleaned == "" {
		cleaned = text
	}
	return country, cleaned
}

// isRegionalIndicator сообщает, является ли руна региональным индикатором
// (из них составляются emoji-флаги).
func isRegionalIndicator(r rune) bool {
	return r >= 0x1F1E6 && r <= 0x1F1FF
}

// stripEmoji удаляет эмодзи и служебные символы (вариационные селекторы,
// ZWJ) из строки.
func stripEmoji(s string) string {
	var b strings.Builder
	for _, r := range s {
		if isEmoji(r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// isEmoji сообщает, относится ли руна к emoji-диапазонам.
func isEmoji(r rune) bool {
	switch {
	case r >= 0x1F1E6 && r <= 0x1F1FF: // региональные индикаторы (флаги)
		return true
	case r >= 0x1F300 && r <= 0x1FAFF: // пиктограммы и символы
		return true
	case r >= 0x2600 && r <= 0x27BF: // misc symbols, dingbats
		return true
	case r == 0xFE0F || r == 0x200D: // вариационный селектор, ZWJ
		return true
	default:
		return false
	}
}
