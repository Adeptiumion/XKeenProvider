package services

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

// secretFileName — имя файла с ключом шифрования (и подписи JWT).
const secretFileName = "secret.key"

// secretBytes — размер ключа AES-256, байт.
const secretBytes = 32

// loadSecret возвращает ключ шифрования из secret.key; если файла нет —
// генерирует новый случайный ключ и сохраняет его. Ключ используется и
// для шифрования учётных данных («миксер»), и для подписи JWT-токенов.
func loadSecret(dir string) ([]byte, error) {
	path := filepath.Join(dir, secretFileName)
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

// encrypt шифрует строку AES-256-GCM и возвращает base64(nonce + ciphertext).
func encrypt(key []byte, plain string) (string, error) {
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

// decrypt расшифровывает строку, полученную encrypt.
func decrypt(key []byte, encoded string) (string, error) {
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

// hashPassword — быстрый salted SHA-256 (на mips PBKDF2 слишком дорог).
func hashPassword(password, salt string) string {
	sum := sha256.Sum256([]byte(salt + password))
	return hex.EncodeToString(sum[:])
}

// verifyPassword — сравнение без утечки по времени.
func verifyPassword(password, salt, expected string) bool {
	return hmac.Equal([]byte(hashPassword(password, salt)), []byte(expected))
}
