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

	"xkeen-provider/internal/configs"
	"xkeen-provider/internal/models"
	"xkeen-provider/internal/services/authmixer"
	"xkeen-provider/pkg/utils"
)

// usersFileName — файл с учётными данными пользователя.
const usersFileName = "users.json"

// authCfgFileName — файл с настройками аутентификации (время жизни токенов).
const authCfgFileName = "auth.json"

// saltBytes — длина соли пароля в байтах.
const saltBytes = 8

// claims — полезная нагрузка JWT-токена.
type claims struct {
	Kind string `json:"kind"` // access | refresh
	jwt.RegisteredClaims
}

// AuthServiceImpl — аутентификация: синглтон-юзер в зашифрованном users.json
// и выпуск/проверка JWT-токенов (access/refresh).
type AuthServiceImpl struct {
	dir    string
	secret []byte
	mu     sync.RWMutex
}

// NewAuthService создаёт сервис аутентификации, готовит ключ шифрования и
// создаёт auth.json, если его ещё нет.
func NewAuthService(dir string) (*AuthServiceImpl, error) {
	secret, err := authmixer.LoadSecret(dir)
	if err != nil {
		return nil, err
	}
	s := &AuthServiceImpl{dir: dir, secret: secret}
	s.ensureAuthCfg()
	return s, nil
}

// Configured сообщает, задан ли уже пользователь панели.
func (s *AuthServiceImpl) Configured() bool {
	_, err := s.loadUser()
	return err == nil
}

// Setup создаёт пользователя (однократно) и возвращает пару токенов.
func (s *AuthServiceImpl) Setup(_ context.Context, username, password string) (models.Tokens, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, err := s.loadUser(); err == nil {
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
	enc, err := authmixer.Encrypt(s.secret, username)
	if err != nil {
		return models.Tokens{}, err
	}
	user := models.User{
		Username: enc,
		Salt:     hex.EncodeToString(salt),
		Hash:     authmixer.HashPassword(password, hex.EncodeToString(salt)),
	}
	if err := s.saveUser(user); err != nil {
		return models.Tokens{}, err
	}
	return s.issueTokens(username)
}

// Login проверяет учётные данные и возвращает пару токенов.
func (s *AuthServiceImpl) Login(_ context.Context, username, password string) (models.Tokens, error) {
	user, err := s.loadUser()
	if err != nil {
		return models.Tokens{}, errors.New("учётные данные не заданы")
	}
	stored, err := authmixer.Decrypt(s.secret, user.Username)
	if err != nil {
		return models.Tokens{}, errors.New("не удалось прочитать учётные данные")
	}
	if stored != username || !authmixer.VerifyPassword(password, user.Salt, user.Hash) {
		return models.Tokens{}, errors.New("неверный логин или пароль")
	}
	return s.issueTokens(username)
}

// Refresh проверяет refresh-токен и выпускает новую пару.
func (s *AuthServiceImpl) Refresh(_ context.Context, refresh string) (models.Tokens, error) {
	c, err := s.parse(refresh)
	if err != nil || c.Kind != "refresh" {
		return models.Tokens{}, errors.New("невалидный refresh-токен")
	}
	return s.issueTokens(c.Subject)
}

// VerifyAccess проверяет access-токен и возвращает имя пользователя.
func (s *AuthServiceImpl) VerifyAccess(_ context.Context, token string) (string, error) {
	c, err := s.parse(token)
	if err != nil || c.Kind != "access" {
		return "", errors.New("невалидный access-токен")
	}
	return c.Subject, nil
}

// issueTokens выпускает пару access/refresh для пользователя.
func (s *AuthServiceImpl) issueTokens(username string) (models.Tokens, error) {
	cfg := s.loadAuthCfg()
	access, err := s.issue(username, "access", cfg.AccessDuration())
	if err != nil {
		return models.Tokens{}, err
	}
	refresh, err := s.issue(username, "refresh", cfg.RefreshDuration())
	if err != nil {
		return models.Tokens{}, err
	}
	return models.Tokens{Access: access, Refresh: refresh}, nil
}

// issue подписывает JWT заданного вида и срока действия.
func (s *AuthServiceImpl) issue(username, kind string, ttl time.Duration) (string, error) {
	now := time.Now()
	c := claims{Kind: kind, RegisteredClaims: jwt.RegisteredClaims{
		Subject:   username,
		ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		IssuedAt:  jwt.NewNumericDate(now),
	}}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString(s.secret)
}

// parse проверяет подпись, алгоритм и срок действия токена.
func (s *AuthServiceImpl) parse(tokenStr string) (*claims, error) {
	c := &claims{}
	tok, err := jwt.ParseWithClaims(tokenStr, c, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("неожиданный метод подписи: %v", t.Header["alg"])
		}
		return s.secret, nil
	}, jwt.WithValidMethods([]string{"HS256"}))
	if err != nil || !tok.Valid {
		return nil, errors.New("невалидный токен")
	}
	return c, nil
}

// loadUser читает пользователя; ошибка — если файла нет или он битый.
func (s *AuthServiceImpl) loadUser() (models.User, error) {
	data, err := os.ReadFile(filepath.Join(s.dir, usersFileName))
	if err != nil {
		return models.User{}, err
	}
	var u models.User
	if err := json.Unmarshal(data, &u); err != nil {
		return models.User{}, err
	}
	return u, nil
}

// saveUser атомарно записывает пользователя.
func (s *AuthServiceImpl) saveUser(u models.User) error {
	data, err := json.MarshalIndent(u, "", "  ")
	if err != nil {
		return err
	}
	return utils.AtomicWriteFile(filepath.Join(s.dir, usersFileName), data)
}

// ensureAuthCfg создаёт auth.json со значениями по умолчанию, если его ещё нет.
func (s *AuthServiceImpl) ensureAuthCfg() {
	path := filepath.Join(s.dir, authCfgFileName)
	if _, err := os.Stat(path); err == nil {
		return
	}
	data, _ := json.MarshalIndent(configs.NewAuthCfg(), "", "  ")
	_ = utils.AtomicWriteFile(path, data)
}

// loadAuthCfg читает auth.json; при ошибке возвращает значения по умолчанию.
func (s *AuthServiceImpl) loadAuthCfg() configs.AuthCfg {
	data, err := os.ReadFile(filepath.Join(s.dir, authCfgFileName))
	if err != nil {
		return configs.NewAuthCfg()
	}
	var cfg configs.AuthCfg
	if err := json.Unmarshal(data, &cfg); err != nil {
		return configs.NewAuthCfg()
	}
	return cfg
}
