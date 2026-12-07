package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"
)

// Срок жизни токенов.
const (
	accessTTL  = 15 * time.Minute
	refreshTTL = 30 * 24 * time.Hour
)

// Tokens — пара JWT: access (короткий) и refresh (долгий).
type Tokens struct {
	Access  string `json:"access"`
	Refresh string `json:"refresh"`
}

// claims — полезная нагрузка JWT-токена.
type claims struct {
	Sub  string `json:"sub"`  // имя пользователя
	Kind string `json:"kind"` // access | refresh
	Exp  int64  `json:"exp"`  // unix-время истечения
}

// issueTokens выпускает пару access/refresh для пользователя.
func (s *Service) issueTokens(username string) (Tokens, error) {
	access, err := s.sign(claims{Sub: username, Kind: "access", Exp: time.Now().Add(accessTTL).Unix()})
	if err != nil {
		return Tokens{}, err
	}
	refresh, err := s.sign(claims{Sub: username, Kind: "refresh", Exp: time.Now().Add(refreshTTL).Unix()})
	if err != nil {
		return Tokens{}, err
	}
	return Tokens{Access: access, Refresh: refresh}, nil
}

// VerifyAccess проверяет access-токен и возвращает имя пользователя.
func (s *Service) VerifyAccess(token string) (string, error) {
	c, err := s.parse(token)
	if err != nil {
		return "", err
	}
	if c.Kind != "access" {
		return "", errors.New("токен не является access-токеном")
	}
	return c.Sub, nil
}

// Refresh проверяет refresh-токен и выпускает новую пару.
func (s *Service) Refresh(token string) (Tokens, error) {
	c, err := s.parse(token)
	if err != nil {
		return Tokens{}, err
	}
	if c.Kind != "refresh" {
		return Tokens{}, errors.New("токен не является refresh-токеном")
	}
	return s.issueTokens(c.Sub)
}

// sign подписывает claims и собирает JWT формата header.payload.signature.
func (s *Service) sign(c claims) (string, error) {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	payload, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	body := header + "." + base64.RawURLEncoding.EncodeToString(payload)
	sig := s.hmac(body)
	return body + "." + sig, nil
}

// parse проверяет подпись и срок действия токена.
func (s *Service) parse(token string) (claims, error) {
	var c claims
	if token == "" {
		return c, errors.New("пустой токен")
	}
	parts := split3(token)
	if len(parts) != 3 {
		return c, errors.New("некорректный токен")
	}
	if !hmac.Equal([]byte(s.hmac(parts[0]+"."+parts[1])), []byte(parts[2])) {
		return c, errors.New("неверная подпись токена")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(payload, &c); err != nil {
		return c, err
	}
	if time.Now().Unix() > c.Exp {
		return c, errors.New("токен истёк")
	}
	return c, nil
}

// hmac — base64url-подпись HMAC-SHA256 от строки.
func (s *Service) hmac(body string) string {
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(body))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// split3 разбивает JWT на три части по точке.
func split3(token string) []string {
	out := make([]string, 0, 3)
	start := 0
	for i := 0; i < len(token); i++ {
		if token[i] == '.' {
			out = append(out, token[start:i])
			start = i + 1
		}
	}
	out = append(out, token[start:])
	return out
}
