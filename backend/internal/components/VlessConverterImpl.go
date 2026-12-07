package components

import (
	"context"

	"xkeen-provider/internal/components/parser"
	"xkeen-provider/internal/models"
)

// VlessConverterImpl — конвертер vless:// ссылок в узлы с каноническим
// outbound'ом для поддерживаемой версии Xray (26.6.27).
type VlessConverterImpl struct {
	tag string
}

// NewVlessConverter создаёт конвертер с заданным тегом outbound'а.
func NewVlessConverter(tag string) *VlessConverterImpl {
	return &VlessConverterImpl{tag: tag}
}

// Convert разбирает vless:// ссылку в узел с готовым outbound'ом.
func (c *VlessConverterImpl) Convert(_ context.Context, link string) (models.Node, error) {
	return parser.ParseLink(link, c.tag)
}
