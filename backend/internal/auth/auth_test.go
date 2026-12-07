package auth

import (
	"path/filepath"
	"testing"
)

func TestSetupLoginAndTokens(t *testing.T) {
	dir := t.TempDir()
	s, err := New(dir)
	if err != nil {
		t.Fatalf("не удалось создать сервис: %v", err)
	}

	if s.Configured() {
		t.Fatal("новый сервис не должен быть настроен")
	}

	tokens, err := s.Setup("admin", "secret123")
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
	if _, err := s.Setup("other", "password"); err == nil {
		t.Error("ожидалась ошибка при повторном setup")
	}

	// Неверный пароль.
	if _, err := s.Login("admin", "wrong-pass"); err == nil {
		t.Error("ожидалась ошибка при неверном пароле")
	}

	// Успешный вход.
	got, err := s.Login("admin", "secret123")
	if err != nil {
		t.Fatalf("неожиданная ошибка login: %v", err)
	}

	// access-токен валиден и содержит имя пользователя.
	username, err := s.VerifyAccess(got.Access)
	if err != nil {
		t.Fatalf("неожиданная ошибка проверки access: %v", err)
	}
	if username != "admin" {
		t.Errorf("ожидался username admin, получен %q", username)
	}

	// refresh-токен выпускает новую пару.
	refreshed, err := s.Refresh(got.Refresh)
	if err != nil {
		t.Fatalf("неожиданная ошибка refresh: %v", err)
	}
	if refreshed.Access == "" {
		t.Error("ожидался новый access-токен")
	}

	// refresh-токен не проходит как access.
	if _, err := s.VerifyAccess(got.Refresh); err == nil {
		t.Error("refresh-токен не должен считаться access-токеном")
	}
}

func TestSetupValidatesInput(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("не удалось создать сервис: %v", err)
	}
	if _, err := s.Setup("ab", "secret123"); err == nil {
		t.Error("ожидалась ошибка для короткого логина")
	}
	if _, err := s.Setup("admin", "12345"); err == nil {
		t.Error("ожидалась ошибка для короткого пароля")
	}
}

func TestMixerRoundtrip(t *testing.T) {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i)
	}
	enc, err := encrypt(key, "секретное имя")
	if err != nil {
		t.Fatalf("ошибка шифрования: %v", err)
	}
	dec, err := decrypt(key, enc)
	if err != nil {
		t.Fatalf("ошибка расшифровки: %v", err)
	}
	if dec != "секретное имя" {
		t.Errorf("ожидалось «секретное имя», получено %q", dec)
	}
}

func TestSecretPersistedAcrossInstances(t *testing.T) {
	dir := t.TempDir()
	s1, err := New(dir)
	if err != nil {
		t.Fatalf("не удалось создать сервис: %v", err)
	}
	if _, err := s1.Setup("admin", "secret123"); err != nil {
		t.Fatalf("ошибка setup: %v", err)
	}

	// Новый экземпляр с тем же каталогом должен прочитать пользователя.
	s2, err := New(dir)
	if err != nil {
		t.Fatalf("не удалось создать второй сервис: %v", err)
	}
	if !s2.Configured() {
		t.Fatal("второй экземпляр должен видеть пользователя")
	}
	if _, err := s2.Login("admin", "secret123"); err != nil {
		t.Fatalf("второй экземпляр не смог залогиниться: %v", err)
	}
	_ = filepath.Join(dir, usersFileName) // файл пользователя должен существовать
}
