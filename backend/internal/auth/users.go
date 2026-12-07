// Package auth отвечает за аутентификацию: хранение пользователя в
// зашифрованном JSON-файле и выпуск/проверку JWT-токенов.
package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// usersFileName — файл с учётными данными пользователя.
const usersFileName = "users.json"

// saltBytes — длина соли пароля, байт.
const saltBytes = 8

// userRecord — зашифрованная запись пользователя. Username шифруется
// «миксером» (AES-GCM); пароль хранится в виде соли + хеша — обратимого
// хранения пароля нет по соображениям безопасности.
type userRecord struct {
	Username string `json:"username"` // зашифрован
	Salt     string `json:"salt"`
	Hash     string `json:"hash"`
}

// Service — сервис аутентификации.
type Service struct {
	dir    string
	secret []byte
	mu     sync.RWMutex
}

// New создаёт сервис аутентификации и подготавливает ключ шифрования.
func New(dir string) (*Service, error) {
	secret, err := loadSecret(dir)
	if err != nil {
		return nil, err
	}
	return &Service{dir: dir, secret: secret}, nil
}

// Configured сообщает, задан ли уже пользователь панели.
func (s *Service) Configured() bool {
	_, err := s.load()
	return err == nil
}

// Setup создаёт пользователя (однократно) и возвращает пару токенов.
func (s *Service) Setup(username, password string) (Tokens, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, err := s.load(); err == nil {
		return Tokens{}, errors.New("учётные данные уже заданы")
	}
	username = strings.TrimSpace(username)
	if len(username) < 3 {
		return Tokens{}, errors.New("логин должен быть не короче 3 символов")
	}
	if len(password) < 6 {
		return Tokens{}, errors.New("пароль должен быть не короче 6 символов")
	}

	salt := make([]byte, saltBytes)
	if _, err := rand.Read(salt); err != nil {
		return Tokens{}, err
	}
	enc, err := encrypt(s.secret, username)
	if err != nil {
		return Tokens{}, err
	}
	rec := userRecord{
		Username: enc,
		Salt:     hex.EncodeToString(salt),
		Hash:     hashPassword(password, hex.EncodeToString(salt)),
	}
	if err := s.save(rec); err != nil {
		return Tokens{}, err
	}
	return s.issueTokens(username)
}

// Login проверяет учётные данные и возвращает пару токенов.
func (s *Service) Login(username, password string) (Tokens, error) {
	rec, err := s.load()
	if err != nil {
		return Tokens{}, errors.New("учётные данные не заданы")
	}
	stored, err := decrypt(s.secret, rec.Username)
	if err != nil {
		return Tokens{}, errors.New("не удалось прочитать учётные данные")
	}
	if stored != username || !verifyPassword(password, rec.Salt, rec.Hash) {
		return Tokens{}, errors.New("неверный логин или пароль")
	}
	return s.issueTokens(username)
}

// load читает запись пользователя; ошибка — если файла нет или он битый.
func (s *Service) load() (userRecord, error) {
	data, err := os.ReadFile(filepath.Join(s.dir, usersFileName))
	if err != nil {
		return userRecord{}, err
	}
	var rec userRecord
	if err := json.Unmarshal(data, &rec); err != nil {
		return userRecord{}, err
	}
	return rec, nil
}

// save атомарно записывает запись пользователя.
func (s *Service) save(rec userRecord) error {
	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(s.dir, usersFileName) + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(s.dir, usersFileName))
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
