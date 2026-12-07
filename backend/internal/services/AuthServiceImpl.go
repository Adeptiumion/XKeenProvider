package services

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"xkeen-provider/internal/models"
)

// Срок жизни токенов.
const (
	accessTTL  = 15 * time.Minute
	refreshTTL = 30 * 24 * time.Hour
)

// usersFileName — файл с учётными данными пользователя.
const usersFileName = "users.json"

// saltBytes — длина соли пароля в байтах.
const saltBytes = 8

// userRecord — зашифрованная запись пользователя. Username шифруется
// «миксером» (AES-GCM); пароль хранится в виде соли + хеша.
type userRecord struct {
	Username string `json:"username"` // зашифрован
	Salt     string `json:"salt"`
	Hash     string `json:"hash"`
}

// claims — полезная нагрузка JWT-токена.
type claims struct {
	Kind string `json:"kind"` // access | refresh
	jwt.RegisteredClaims
}

// AuthServiceImpl — сервис аутентификации: пользователь в зашифрованном
// файле users.json и выпуск/проверка JWT-токенов.
type AuthServiceImpl struct {
	dir    string
	secret []byte
	mu     sync.RWMutex
}

// NewAuthService создаёт сервис аутентификации и готовит ключ шифрования.
func NewAuthService(dir string) (*AuthServiceImpl, error) {
	secret, err := loadSecret(dir)
	if err != nil {
		return nil, err
	}
	return &AuthServiceImpl{dir: dir, secret: secret}, nil
}

// Configured сообщает, задан ли уже пользователь панели.
func (s *AuthServiceImpl) Configured() bool {
	_, err := s.load()
	return err == nil
}

// Setup создаёт пользователя (однократно) и возвращает пару токенов.
func (s *AuthServiceImpl) Setup(_ context.Context, username, password string) (models.Tokens, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, err := s.load(); err == nil {
		return models.Tokens{}, errors.New("учётные данные уже заданы")
	}
	username = strings.TrimSpace(username)
	if len(username) < 3 {
		return models.Tokens{}, errors.New("логин должен быть не короче 3 символов")
	}
	if len(password) < 6 {
		return models.Tokens{}, errors.New("пароль должен быть не короче 6 символов")
	}

	salt := make([]byte, saltBytes)
	if _, err := rand.Read(salt); err != nil {
		return models.Tokens{}, err
	}
	enc, err := encrypt(s.secret, username)
	if err != nil {
		return models.Tokens{}, err
	}
	rec := userRecord{
		Username: enc,
		Salt:     hex.EncodeToString(salt),
		Hash:     hashPassword(password, hex.EncodeToString(salt)),
	}
	if err := s.save(rec); err != nil {
		return models.Tokens{}, err
	}
	return s.issueTokens(username)
}

// Login проверяет учётные данные и возвращает пару токенов.
func (s *AuthServiceImpl) Login(_ context.Context, username, password string) (models.Tokens, error) {
	rec, err := s.load()
	if err != nil {
		return models.Tokens{}, errors.New("учётные данные не заданы")
	}
	stored, err := decrypt(s.secret, rec.Username)
	if err != nil {
		return models.Tokens{}, errors.New("не удалось прочитать учётные данные")
	}
	if stored != username || !verifyPassword(password, rec.Salt, rec.Hash) {
		return models.Tokens{}, errors.New("неверный логин или пароль")
	}
	return s.issueTokens(username)
}

// Refresh проверяет refresh-токен и выпускает новую пару.
func (s *AuthServiceImpl) Refresh(_ context.Context, refreshToken string) (models.Tokens, error) {
	c, err := s.parse(refreshToken)
	if err != nil {
		return models.Tokens{}, err
	}
	if c.Kind != "refresh" {
		return models.Tokens{}, errors.New("токен не является refresh-токеном")
	}
	return s.issueTokens(c.Subject)
}

// VerifyAccess проверяет access-токен и возвращает имя пользователя.
func (s *AuthServiceImpl) VerifyAccess(_ context.Context, token string) (string, error) {
	c, err := s.parse(token)
	if err != nil {
		return "", err
	}
	if c.Kind != "access" {
		return "", errors.New("токен не является access-токеном")
	}
	return c.Subject, nil
}

// issueTokens выпускает пару access/refresh для пользователя.
func (s *AuthServiceImpl) issueTokens(username string) (models.Tokens, error) {
	access, err := s.issue(username, "access", accessTTL)
	if err != nil {
		return models.Tokens{}, err
	}
	refresh, err := s.issue(username, "refresh", refreshTTL)
	if err != nil {
		return models.Tokens{}, err
	}
	return models.Tokens{Access: access, Refresh: refresh}, nil
}

// issue подписывает JWT заданного вида и срока действия.
func (s *AuthServiceImpl) issue(username, kind string, ttl time.Duration) (string, error) {
	now := time.Now()
	c := claims{
		Kind: kind,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   username,
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
			IssuedAt:  jwt.NewNumericDate(now),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, c)
	return token.SignedString(s.secret)
}

// parse проверяет подпись, алгоритм и срок действия токена.
func (s *AuthServiceImpl) parse(tokenStr string) (*claims, error) {
	c := &claims{}
	token, err := jwt.ParseWithClaims(tokenStr, c, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("неожиданный метод подписи: %v", t.Header["alg"])
		}
		return s.secret, nil
	}, jwt.WithValidMethods([]string{"HS256"}))
	if err != nil {
		return nil, err
	}
	if !token.Valid {
		return nil, errors.New("невалидный токен")
	}
	return c, nil
}

// load читает запись пользователя; ошибка — если файла нет или он битый.
func (s *AuthServiceImpl) load() (userRecord, error) {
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
func (s *AuthServiceImpl) save(rec userRecord) error {
	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(s.dir, usersFileName), data)
}

// writeFileAtomic — атомарная запись через временный файл.
func writeFileAtomic(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
