package website

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/store"
)

// Storage is the Repository in the local database.
type Storage struct{ DB *sql.DB }

// The columns of the directory profile are read only to move them to site_profile.
const columns = "id, name, url, kind, username, password_set, post_url, allow_local, created_at"

func scan(row interface{ Scan(...any) error }) (Website, error) {
	var w Website
	var created int64
	err := row.Scan(&w.ID, &w.Name, &w.URL, &w.Kind, &w.Username, &w.PasswordSet, &w.PostURL, &w.AllowLocal, &created)
	w.CreatedAt = time.UnixMilli(created).UTC()
	return w, err
}

// List returns all websites by name.
func (s Storage) List(ctx context.Context) ([]Website, error) {
	rows, err := s.DB.QueryContext(ctx, "SELECT "+columns+" FROM website ORDER BY name COLLATE NOCASE, id")
	if err != nil {
		return nil, fmt.Errorf("list websites: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []Website{}
	for rows.Next() {
		w, err := scan(rows)
		if err != nil {
			return nil, fmt.Errorf("list websites: %w", err)
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// Get returns one website.
func (s Storage) Get(ctx context.Context, id string) (Website, error) {
	w, err := scan(s.DB.QueryRowContext(ctx, "SELECT "+columns+" FROM website WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return Website{}, fault.New("website.not_found")
	}
	if err != nil {
		return Website{}, fmt.Errorf("read website: %w", err)
	}
	return w, nil
}

// Save adds a website or changes how to reach it.
func (s Storage) Save(ctx context.Context, w Website) error {
	_, err := s.DB.ExecContext(ctx, `
		INSERT INTO website (id, name, url, kind, username, password_set, post_url, allow_local, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET name = excluded.name, url = excluded.url, kind = excluded.kind,
			username = excluded.username, password_set = excluded.password_set,
			post_url = excluded.post_url, allow_local = excluded.allow_local`,
		w.ID, w.Name, w.URL, w.Kind, w.Username, w.PasswordSet, w.PostURL, w.AllowLocal, w.CreatedAt.UnixMilli())
	if err != nil {
		return fmt.Errorf("save website: %w", err)
	}
	return nil
}

// Delete removes a website with its post versions and directory marks.
func (s Storage) Delete(ctx context.Context, id string) error {
	res, err := s.DB.ExecContext(ctx, "DELETE FROM website WHERE id = ?", id)
	return store.One(res, err, "website.not_found")
}
