package interfaces

import (
	"context"

	"xkeen-provider/internal/models"
)

// AuthService — сервис аутентификации: пользователь в зашифрованном файле
// и выпуск/проверка JWT-токенов (access/refresh).
type AuthService interface {
	// Configured сообщает, задан ли уже пользователь панели.
	Configured() bool

	// Setup создаёт пользователя (однократно) и возвращает пару токенов.
	Setup(ctx context.Context, username, password string) (models.Tokens, error)

	// Login проверяет учётные данные и возвращает пару токенов.
	Login(ctx context.Context, username, password string) (models.Tokens, error)

	// Refresh проверяет refresh-токен и выпускает новую пару.
	Refresh(ctx context.Context, refreshToken string) (models.Tokens, error)

	// VerifyAccess проверяет access-токен и возвращает имя пользователя.
	VerifyAccess(ctx context.Context, token string) (string, error)
}
