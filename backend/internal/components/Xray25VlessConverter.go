package components

import (
	"context"

	"xkeen-provider/internal/models"
)

// Xray25VlessConverter — конвертер ссылок для Xray 25.x (эра xhttp).
type Xray25VlessConverter struct {
	tag string
}

// NewXray25VlessConverter создаёт конвертер с заданным тегом outbound'а.
func NewXray25VlessConverter(tag string) *Xray25VlessConverter {
	return &Xray25VlessConverter{tag: proxyTag(tag)}
}

// Convert разбирает ссылку в узел с каноническим outbound'ом.
func (c *Xray25VlessConverter) Convert(_ context.Context, link string) (models.Node, error) {
	return parseLink(link, c.tag)
}

// Supports сообщает, что конвертер подходит для ядер 25.x.
func (c *Xray25VlessConverter) Supports(v models.XrayVersion) bool {
	return v.XHttp && !v.CertPinning
}
