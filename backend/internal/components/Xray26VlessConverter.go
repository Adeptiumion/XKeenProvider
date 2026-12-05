package components

import (
	"context"

	"xkeen-provider/internal/models"
)

// Xray26VlessConverter — конвертер ссылок для Xray >= 26 (xhttp + пиннинг).
type Xray26VlessConverter struct {
	tag string
}

// NewXray26VlessConverter создаёт конвертер с заданным тегом outbound'а.
func NewXray26VlessConverter(tag string) *Xray26VlessConverter {
	return &Xray26VlessConverter{tag: proxyTag(tag)}
}

// Convert разбирает ссылку в узел с каноническим outbound'ом.
func (c *Xray26VlessConverter) Convert(_ context.Context, link string) (models.Node, error) {
	return parseLink(link, c.tag)
}

// Supports сообщает, что конвертер подходит для ядер >= 26.
func (c *Xray26VlessConverter) Supports(v models.XrayVersion) bool {
	return v.CertPinning
}
