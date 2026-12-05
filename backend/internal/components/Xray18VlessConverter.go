package components

import (
	"context"

	"xkeen-provider/internal/models"
)

// Xray18VlessConverter — конвертер ссылок для Xray < 25 (эра splithttp).
type Xray18VlessConverter struct {
	tag string
}

// NewXray18VlessConverter создаёт конвертер с заданным тегом outbound'а.
func NewXray18VlessConverter(tag string) *Xray18VlessConverter {
	return &Xray18VlessConverter{tag: proxyTag(tag)}
}

// Convert разбирает ссылку в узел с каноническим outbound'ом.
func (c *Xray18VlessConverter) Convert(_ context.Context, link string) (models.Node, error) {
	return parseLink(link, c.tag)
}

// Supports сообщает, что конвертер подходит для ядер без xhttp (< 25).
func (c *Xray18VlessConverter) Supports(v models.XrayVersion) bool {
	return !v.XHttp
}
