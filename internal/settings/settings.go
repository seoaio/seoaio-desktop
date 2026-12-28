// Package settings keeps how the person wants the app to look.
package settings

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"slices"
	"strings"

	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/store"
)

// Settings of the app.
type Settings struct {
	Language string `json:"language" ts_type:"'vi' | 'en'"`
	Theme    string `json:"theme" ts_type:"'system' | 'light' | 'dark'"`
	// AutoSend lets the app agree to the terms of a place and send its form, for the one place
	// the person chose. It is off until the person turns it on.
	AutoSend bool `json:"autoSend"`
}

// Service reads and writes settings in the local database.
type Service struct{ DB *sql.DB }

// Get returns the settings, with defaults for what was never chosen.
func (s *Service) Get(ctx context.Context) (Settings, error) {
	out := Settings{Language: systemLanguage(), Theme: "system"}
	rows, err := s.DB.QueryContext(ctx, "SELECT key, value FROM setting")
	if err != nil {
		return Settings{}, fmt.Errorf("read settings: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return Settings{}, fmt.Errorf("read settings: %w", err)
		}
		switch key {
		case "language":
			out.Language = value
		case "theme":
			out.Theme = value
		case "auto_send":
			out.AutoSend = value == "1"
		}
	}
	return out, rows.Err()
}

// systemLanguage falls back to Vietnamese, the language of most people who use SEOAIO. Apps
// that are started with a double click on macOS get no LANG at all.
func systemLanguage() string {
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(key); v != "" && v != "C" && v != "C.UTF-8" && v != "POSIX" {
			if strings.HasPrefix(v, "vi") {
				return "vi"
			}
			return "en"
		}
	}
	return "vi"
}

// Save stores the settings.
func (s *Service) Save(ctx context.Context, in Settings) error {
	if !slices.Contains([]string{"vi", "en"}, in.Language) || !slices.Contains([]string{"system", "light", "dark"}, in.Theme) {
		return fault.New("settings.unknown")
	}
	auto := "0"
	if in.AutoSend {
		auto = "1"
	}
	return store.WithinTx(ctx, s.DB, func(tx *sql.Tx) error {
		for key, value := range map[string]string{"language": in.Language, "theme": in.Theme, "auto_send": auto} {
			_, err := tx.ExecContext(ctx, "INSERT INTO setting (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value", key, value)
			if err != nil {
				return fmt.Errorf("save settings: %w", err)
			}
		}
		return nil
	})
}
