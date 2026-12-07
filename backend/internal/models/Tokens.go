package models

// Tokens — пара JWT-токенов аутентификации.
type Tokens struct {
	// Access — короткоживущий токен доступа.
	Access string `json:"access"`
	// Refresh — долгоживущий токен обновления.
	Refresh string `json:"refresh"`
}
