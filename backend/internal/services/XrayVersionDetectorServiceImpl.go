package services

import (
	"context"
	"fmt"
	"sync"
	"time"

	"xkeen-provider/internal/models"
	"xkeen-provider/internal/services/helpers"
	"xkeen-provider/pkg/utils"
)

// versionTTL — период кэширования результата определения версии Xray.
const versionTTL = time.Hour

// XrayVersionDetectorServiceImpl — определяет версию Xray через `xray -version`.
type XrayVersionDetectorServiceImpl struct {
	binary string
	run    func(ctx context.Context, name string, args ...string) ([]byte, error)

	mu       sync.Mutex
	cached   models.XrayVersion
	cachedAt time.Time
}

// NewXrayVersionDetectorService создаёт детектор версии Xray.
func NewXrayVersionDetectorService(binary string) *XrayVersionDetectorServiceImpl {
	if binary == "" {
		binary = helpers.FindXray()
	}
	return &XrayVersionDetectorServiceImpl{
		binary: binary,
		run:    helpers.RunCommand,
	}
}

// Detect возвращает версию установленного Xray.
//
// Результат кэшируется на versionTTL. Если версию определить не удалось,
// возвращается ошибка — по ней UI показывает предупреждение.
func (s *XrayVersionDetectorServiceImpl) Detect(ctx context.Context) (models.XrayVersion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.cachedAt.IsZero() && time.Since(s.cachedAt) < versionTTL {
		return s.cached, nil
	}

	v, err := s.detect(ctx)
	if err != nil {
		return models.XrayVersion{}, err
	}
	s.cached = v
	s.cachedAt = time.Now()
	return v, nil
}

// detect пробует оба варианта аргумента и парсит первую строку вывода.
func (s *XrayVersionDetectorServiceImpl) detect(ctx context.Context) (models.XrayVersion, error) {
	for _, flag := range []string{"-version", "version"} {
		out, err := s.run(ctx, s.binary, flag)
		if err != nil {
			continue
		}
		if v, ok := models.ParseXrayVersion(string(out)); ok {
			utils.Info("обнаружен Xray " + v.Raw)
			return v, nil
		}
	}
	return models.XrayVersion{}, fmt.Errorf("версия Xray не определена")
}
