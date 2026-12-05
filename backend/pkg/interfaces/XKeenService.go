package interfaces

import (
	"context"

	"xkeen-provider/internal/models"
)

// XKeenService — сервис XKeen: управление прокси-ядром, подпиской и конфигом.
//
// Это прикладной сервис (оркестратор): он использует ConverterService для
// конвертации подписок, NetStatsService для измерения пинга/адресов и
// XrayVersionDetectorService для определения версии ядра.
type XKeenService interface {
	// Configure задаёт путь к каталогу конфигов Xray (04_outbounds.json).
	Configure(ctx context.Context, path string) error

	// LoadSource принимает URL подписки или одиночную vless/trojan-ссылку.
	LoadSource(ctx context.Context, source string) error

	// Refresh перечитывает подписку, обновляет узлы и запускает
	// микроподключения в фоне.
	Refresh(ctx context.Context) error

	// Ping измеряет TCP-пинг и реальные адреса всех узлов.
	Ping(ctx context.Context) error

	// CheckExitIP проверяет узел по индексу реальным микроподключением.
	CheckExitIP(ctx context.Context, index int) error

	// Apply применяет узел по индексу (пишет 04_outbounds.json и перезапускает).
	Apply(ctx context.Context, index int) error

	// SetAuto включает/выключает авто-подбор с заданным периодом.
	SetAuto(ctx context.Context, enabled bool, interval int) error

	// Enable включает прокси.
	Enable(ctx context.Context) error

	// Disable выключает прокси.
	Disable(ctx context.Context) error

	// Restart перезапускает xkeen.
	Restart(ctx context.Context) error

	// State возвращает состояние для UI.
	State(ctx context.Context) (models.State, error)

	// AuthStatus сообщает, настроены ли учётные данные панели.
	AuthStatus(ctx context.Context) bool

	// ConfigureAuth создаёт логин/пароль (однократно).
	ConfigureAuth(ctx context.Context, username, password string) error

	// CheckCredentials проверяет Basic-авторизацию.
	CheckCredentials(ctx context.Context, username, password string) bool
}
