// Package interfaces содержит контракты (интерфейсы) для инъекции зависимостей.
//
// Конкретные реализации лежат в internal/services и internal/components.
// Зависимости в структурах типизируются интерфейсами, а реализации
// подставляются в конструкторах — это даёт удобство тестирования:
// тяжёлые адаптеры (HTTP, exec, сеть) заменяются подделками.
package interfaces

import (
	"context"

	"xkeen-provider/internal/models"
)

// XrayVersionDetectorService определяет версию и возможности ядра Xray.
//
// От версии зависит формат outbound'ов (splithttp/xhttp, allowInsecure/
// пиннинг сертификата, Reality), поэтому выбор конвертера и адаптера
// происходит по результату Detect.
type XrayVersionDetectorService interface {
	// Detect возвращает версию установленного Xray и матрицу его возможностей.
	//
	// Если версию определить не удалось, реализация возвращает «современное»
	// ядро (models.ModernXrayVersion), а не ошибку: сервис должен оставаться
	// работоспособным даже без бинаря xray в PATH.
	Detect(ctx context.Context) (models.XrayVersion, error)
}
