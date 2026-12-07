package interfaces

import (
	"context"

	"xkeen-provider/internal/models"
)

// VlessConverter конвертирует vless:// ссылку в узел с каноническим
// outbound'ом для поддерживаемой версии Xray (26.6.27).
type VlessConverter interface {
	// Convert разбирает ссылку в узел: имя берётся из фрагмента ссылки,
	// адрес и порт — из URL, outbound собирается по query-параметрам.
	Convert(ctx context.Context, link string) (models.Node, error)
}
