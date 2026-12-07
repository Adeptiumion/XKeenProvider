package configs

import "time"

// Значения по умолчанию для конфига аутентификации.
const (
	// DefaultAccessTTL — время жизни access-токена по умолчанию, сек (15 мин).
	DefaultAccessTTL = 900
	// DefaultRefreshTTL — время жизни refresh-токена по умолчанию, сек (30 дней).
	DefaultRefreshTTL = 30 * 24 * 3600
)

// AuthCfg — модель auth.json (настройки аутентификации: время жизни токенов).
type AuthCfg struct {
	// AccessTTL — время жизни access-токена, сек.
	AccessTTL int `json:"access_ttl"`
	// RefreshTTL — время жизни refresh-токена, сек.
	RefreshTTL int `json:"refresh_ttl"`
}

// NewAuthCfg возвращает конфиг аутентификации со значениями по умолчанию.
func NewAuthCfg() AuthCfg {
	return AuthCfg{AccessTTL: DefaultAccessTTL, RefreshTTL: DefaultRefreshTTL}
}

// AccessDuration возвращает время жизни access-токена; при невалидном значении
// подставляется значение по умолчанию.
func (c *AuthCfg) AccessDuration() time.Duration {
	if c.AccessTTL <= 0 {
		return DefaultAccessTTL * time.Second
	}
	return time.Duration(c.AccessTTL) * time.Second
}

// RefreshDuration возвращает время жизни refresh-токена; при невалидном
// значении подставляется значение по умолчанию.
func (c *AuthCfg) RefreshDuration() time.Duration {
	if c.RefreshTTL <= 0 {
		return DefaultRefreshTTL * time.Second
	}
	return time.Duration(c.RefreshTTL) * time.Second
}
