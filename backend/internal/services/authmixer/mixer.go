// Package authmixer содержит функции шифрования учётных данных и хеширования
// пароля («миксер»).
package authmixer

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
)

// SecretFileName — имя файла с ключом шифрования (и подписи JWT).
const SecretFileName = "secret.key"

// secretBytes — размер ключа AES-256, байт.
const secretBytes = 32

// LoadSecret возвращает ключ шифрования из secret.key; если файла нет —
// генерирует новый случайный ключ и сохраняет его.
func LoadSecret(dir string) ([]byte, error) {
	path := filepath.Join(dir, SecretFileName)
	if data, err := os.ReadFile(path); err == nil && len(data) == secretBytes {
		return data, nil
	}

	key := make([]byte, secretBytes)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, key, 0o600); err != nil {
		return nil, err
	}
	return key, nil
}

// Encrypt шифрует строку AES-256-GCM и возвращает base64(nonce + ciphertext).
func Encrypt(key []byte, plain string) (string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	out := gcm.Seal(nonce, nonce, []byte(plain), nil)
	return base64.StdEncoding.EncodeToString(out), nil
}

// Decrypt расшифровывает строку, полученную Encrypt.
func Decrypt(key []byte, encoded string) (string, error) {
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(data) < gcm.NonceSize() {
		return "", errors.New("некорректные зашифрованные данные")
	}
	nonce, ciphertext := data[:gcm.NonceSize()], data[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

// HashPassword — быстрый salted SHA-256 (на mips PBKDF2 слишком дорог).
func HashPassword(password, salt string) string {
	sum := sha256.Sum256([]byte(salt + password))
	return hex.EncodeToString(sum[:])
}

// VerifyPassword — сравнение без утечки по времени.
func VerifyPassword(password, salt, expected string) bool {
	return hmac.Equal([]byte(HashPassword(password, salt)), []byte(expected))
}
