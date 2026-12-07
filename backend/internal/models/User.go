package models

// User — единственный (синглтон) пользователь панели.
//
// Соответствует файлу users.json. Username хранится в зашифрованном виде,
// пароль — в виде соли и хеша (обратимое хранение пароля отсутствует).
type User struct {
	// Username — логин (в файле зашифрован «миксером»).
	Username string `json:"username"`
	// Salt — соль хеша пароля.
	Salt string `json:"salt"`
	// Hash — хеш пароля (salt + SHA-256).
	Hash string `json:"hash"`
}
