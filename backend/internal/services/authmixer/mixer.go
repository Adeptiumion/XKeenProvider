// Package authmixer содержит функции шифрования учётных данных и хеширования
// пароля. Шифрование — готовой библиотекой nacl/secretbox (XSalsa20-Poly1305).
package authmixer

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/crypto/nacl/secretbox"
)

// SecretFileName — имя файла с ключом шифрования (и подписи JWT).
const SecretFileName = "secret.key"

// secretBytes — размер ключа, байт (для secretbox это всегда 32).
const secretBytes = 32

// nonceBytes — размер nonce для secretbox, байт.
const nonceBytes = 24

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

// Encrypt шифрует строку (secretbox) и возвращает base64(nonce + ciphertext).
func Encrypt(key []byte, plain string) (string, error) {
	var secretKey [secretBytes]byte
	copy(secretKey[:], key)

	var nonce [nonceBytes]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return "", err
	}

	out := secretbox.Seal(nonce[:], []byte(plain), &nonce, &secretKey)
	return base64.StdEncoding.EncodeToString(out), nil
}

// Decrypt расшифровывает строку, полученную Encrypt.
func Decrypt(key []byte, encoded string) (string, error) {
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", err
	}
	if len(data) < nonceBytes+secretbox.Overhead {
		return "", errors.New("некорректные зашифрованные данные")
	}

	var secretKey [secretBytes]byte
	copy(secretKey[:], key)

	var nonce [nonceBytes]byte
	copy(nonce[:], data[:nonceBytes])

	plain, ok := secretbox.Open(nil, data[nonceBytes:], &nonce, &secretKey)
	if !ok {
		return "", errors.New("не удалось расшифровать данные")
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
