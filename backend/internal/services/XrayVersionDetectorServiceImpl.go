package services

import (
	"context"
	"fmt"
	"sync"
	"time"

	"xkeen-provider/internal/models"
	"xkeen-provider/pkg/utils"
)

// versionTTL — период кэширования результата определения версии Xray.
const versionTTL = time.Hour

// XrayVersionDetectorServiceImpl — определяет версию Xray через `xray -version`.
type XrayVersionDetectorServiceImpl struct {
	binary string
	ttl    time.Duration
	run    func(ctx context.Context, name string, args ...string) ([]byte, error)

	mu       sync.Mutex
	cached   models.XrayVersion
	cachedAt time.Time
}

// NewXrayVersionDetectorService создаёт детектор версии Xray.
func NewXrayVersionDetectorService(binary string) *XrayVersionDetectorServiceImpl {
	if binary == "" {
		binary = findXray()
	}
	return &XrayVersionDetectorServiceImpl{
		binary: binary,
		ttl:    versionTTL,
		run:    runCommand,
	}
}

// Detect возвращает версию Xray и матрицу его возможностей.
//
// Результат кэшируется на versionTTL; если определить версию не удалось,
// возвращается «современное» ядро без ошибки.
func (s *XrayVersionDetectorServiceImpl) Detect(ctx context.Context) (models.XrayVersion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.cachedAt.IsZero() && time.Since(s.cachedAt) < s.ttl {
		return s.cached, nil
	}

	v, err := s.detect(ctx)
	if err != nil {
		utils.Warn("версия Xray не определена — предполагаю современное ядро")
		v = models.ModernXrayVersion()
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
