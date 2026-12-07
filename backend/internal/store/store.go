// Package store отвечает за чтение и запись файлов состояния в каталоге
// приложения: config.json и subscription.json.
package store

import (
	"encoding/json"
	"os"
	"path/filepath"

	"xkeen-provider/internal/model"
)

// Store — файловое хранилище состояния панели.
type Store struct {
	dir string
}

// New создаёт хранилище, привязанное к каталогу приложения.
func New(dir string) *Store {
	return &Store{dir: dir}
}

// LoadConfig читает config.json; если файла нет — отдаёт конфиг по умолчанию.
func (s *Store) LoadConfig() (model.Config, error) {
	data, err := os.ReadFile(s.configPath())
	if err != nil {
		if os.IsNotExist(err) {
			return model.NewConfig(), nil
		}
		return model.Config{}, err
	}
	var cfg model.Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return model.NewConfig(), nil
	}
	cfg.SanitizeInterval()
	return cfg, nil
}

// SaveConfig атомарно записывает config.json.
func (s *Store) SaveConfig(cfg model.Config) error {
	cfg.SanitizeInterval()
	return s.writeJSON(s.configPath(), cfg)
}

// LoadSubscription читает subscription.json; при отсутствии — пустую подписку.
func (s *Store) LoadSubscription() (model.Subscription, error) {
	data, err := os.ReadFile(s.subscriptionPath())
	if err != nil {
		if os.IsNotExist(err) {
			return model.Subscription{}, nil
		}
		return model.Subscription{}, err
	}
	var sub model.Subscription
	if err := json.Unmarshal(data, &sub); err != nil {
		return model.Subscription{}, nil
	}
	return sub, nil
}

// SaveSubscription атомарно записывает subscription.json.
func (s *Store) SaveSubscription(sub model.Subscription) error {
	return s.writeJSON(s.subscriptionPath(), sub)
}

func (s *Store) configPath() string       { return filepath.Join(s.dir, "config.json") }
func (s *Store) subscriptionPath() string { return filepath.Join(s.dir, "subscription.json") }

// writeJSON сериализует объект и атомарно записывает его в файл.
func (s *Store) writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
