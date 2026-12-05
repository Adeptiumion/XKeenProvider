package interfaces

import (
	"context"

	"xkeen-provider/internal/models"
)

// VlessConverter конвертирует vless:// или trojan:// ссылку в узел с
// каноническим (современным) outbound'ом.
//
// Реализаций несколько, потому что форматы конфигов отличаются для разных
// версий Xray (splithttp/xhttp, allowInsecure/пиннинг сертификата). Нужную
// реализацию выбирает ConverterService по результату Supports.
type VlessConverter interface {
	// Convert разбирает ссылку в узел: имя берётся из фрагмента ссылки,
	// адрес и порт — из URL, outbound собирается по query-параметрам.
	Convert(ctx context.Context, link string) (models.Node, error)

	// Supports сообщает, подходит ли конвертер для заданной версии Xray.
	Supports(version models.XrayVersion) bool
}
