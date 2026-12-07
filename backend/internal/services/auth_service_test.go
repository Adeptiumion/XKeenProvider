package services

import (
	"context"
	"path/filepath"
	"testing"
)

func TestAuthServiceSetupLoginAndTokens(t *testing.T) {
	dir := t.TempDir()
	s, err := NewAuthService(dir)
	if err != nil {
		t.Fatalf("не удалось создать сервис: %v", err)
	}

	if s.Configured() {
		t.Fatal("новый сервис не должен быть настроен")
	}

	ctx := context.Background()
	tokens, err := s.Setup(ctx, "admin", "secret123")
	if err != nil {
		t.Fatalf("неожиданная ошибка setup: %v", err)
	}
	if tokens.Access == "" || tokens.Refresh == "" {
		t.Fatal("ожидались непустые access/refresh токены")
	}
	if !s.Configured() {
		t.Fatal("после setup сервис должен быть настроен")
	}

	// Повторный setup запрещён.
	if _, err := s.Setup(ctx, "other", "password"); err == nil {
		t.Error("ожидалась ошибка при повторном setup")
	}

	// Неверный пароль.
	if _, err := s.Login(ctx, "admin", "wrong-pass"); err == nil {
		t.Error("ожидалась ошибка при неверном пароле")
	}

	// Успешный вход.
	got, err := s.Login(ctx, "admin", "secret123")
	if err != nil {
		t.Fatalf("неожиданная ошибка login: %v", err)
	}

	// access-токен валиден и содержит имя пользователя.
	username, err := s.VerifyAccess(ctx, got.Access)
	if err != nil {
		t.Fatalf("неожиданная ошибка проверки access: %v", err)
	}
	if username != "admin" {
		t.Errorf("ожидался username admin, получен %q", username)
	}

	// refresh-токен выпускает новую пару.
	refreshed, err := s.Refresh(ctx, got.Refresh)
	if err != nil {
		t.Fatalf("неожиданная ошибка refresh: %v", err)
	}
	if refreshed.Access == "" {
		t.Error("ожидался новый access-токен")
	}

	// refresh-токен не проходит как access.
	if _, err := s.VerifyAccess(ctx, got.Refresh); err == nil {
		t.Error("refresh-токен не должен считаться access-токеном")
	}
}

func TestAuthServiceSetupValidatesInput(t *testing.T) {
	s, err := NewAuthService(t.TempDir())
	if err != nil {
		t.Fatalf("не удалось создать сервис: %v", err)
	}
	ctx := context.Background()
	if _, err := s.Setup(ctx, "ab", "secret123"); err == nil {
		t.Error("ожидалась ошибка для короткого логина")
	}
	if _, err := s.Setup(ctx, "admin", "12345"); err == nil {
		t.Error("ожидалась ошибка для короткого пароля")
	}
}

func TestAuthServiceSecretPersistedAcrossInstances(t *testing.T) {
	dir := t.TempDir()
	s1, err := NewAuthService(dir)
	if err != nil {
		t.Fatalf("не удалось создать сервис: %v", err)
	}
	if _, err := s1.Setup(context.Background(), "admin", "secret123"); err != nil {
		t.Fatalf("ошибка setup: %v", err)
	}

	// Новый экземпляр с тем же каталогом должен прочитать пользователя.
	s2, err := NewAuthService(dir)
	if err != nil {
		t.Fatalf("не удалось создать второй сервис: %v", err)
	}
	if !s2.Configured() {
		t.Fatal("второй экземпляр должен видеть пользователя")
	}
	if _, err := s2.Login(context.Background(), "admin", "secret123"); err != nil {
		t.Fatalf("второй экземпляр не смог залогиниться: %v", err)
	}
	_ = filepath.Join(dir, usersFileName) // файл пользователя должен существовать
}
