package interfaces

import (
	"context"

	"xkeen-provider/internal/models"
)

// XrayVersionDetectorService определяет версию установленного ядра Xray.
//
// Используется только для предупреждения о возможной неподдержке, когда
// установленная версия не совпадает с поддерживаемой (26.6.27).
type XrayVersionDetectorService interface {
	// Detect возвращает версию установленного Xray.
	//
	// Если версию определить не удалось, возвращается ошибка: по ней UI
	// показывает предупреждение.
	Detect(ctx context.Context) (models.XrayVersion, error)
}
