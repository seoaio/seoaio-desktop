package directory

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

const columns = "id, name, url, category, country, language, price, note"

func scan(row interface{ Scan(...any) error }) (Directory, error) {
	d := Directory{Own: true}
	return d, row.Scan(&d.ID, &d.Name, &d.URL, &d.Category, &d.Country, &d.Language, &d.Price, &d.Note)
}

// List returns the person's own directories, the latest first.
func (s Storage) List(ctx context.Context) ([]Directory, error) {
	rows, err := s.DB.QueryContext(ctx, "SELECT "+columns+" FROM own_directory ORDER BY created_at DESC, id")
	if err != nil {
		return nil, fmt.Errorf("list directories: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []Directory{}
	for rows.Next() {
		d, err := scan(rows)
		if err != nil {
			return nil, fmt.Errorf("list directories: %w", err)
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// Get returns one of the person's own directories.
func (s Storage) Get(ctx context.Context, id string) (Directory, error) {
	d, err := scan(s.DB.QueryRowContext(ctx, "SELECT "+columns+" FROM own_directory WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return Directory{}, fault.New("directory.not_found")
	}
	if err != nil {
		return Directory{}, fmt.Errorf("read directory: %w", err)
	}
	return d, nil
}

// Save adds or changes a directory.
func (s Storage) Save(ctx context.Context, d Directory) error {
	_, err := s.DB.ExecContext(ctx, `
		INSERT INTO own_directory (id, name, url, category, country, language, price, note, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET name = excluded.name, url = excluded.url, category = excluded.category,
			country = excluded.country, language = excluded.language, price = excluded.price, note = excluded.note`,
		d.ID, d.Name, d.URL, d.Category, d.Country, d.Language, d.Price, d.Note, time.Now().UnixMilli())
	if store.IsDuplicate(err) {
		return fault.New("directory.known")
	}
	if err != nil {
		return fmt.Errorf("save directory: %w", err)
	}
	return nil
}

// Delete removes a directory and its marks.
func (s Storage) Delete(ctx context.Context, id string) error {
	return store.WithinTx(ctx, s.DB, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, "DELETE FROM own_directory WHERE id = ?", id)
		if err := store.One(res, err, "directory.not_found"); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "DELETE FROM directory_mark WHERE directory_id = ?", id)
		return err
	})
}

// Marks returns the marks of one website by directory.
func (s Storage) Marks(ctx context.Context, websiteID string) (map[string]Mark, error) {
	rows, err := s.DB.QueryContext(ctx, "SELECT directory_id, state, day, note FROM directory_mark WHERE website_id = ?", websiteID)
	if err != nil {
		return nil, fmt.Errorf("list marks: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := map[string]Mark{}
	for rows.Next() {
		var id string
		var m Mark
		if err := rows.Scan(&id, &m.State, &m.Day, &m.Note); err != nil {
			return nil, fmt.Errorf("list marks: %w", err)
		}
		out[id] = m
	}
	return out, rows.Err()
}

// SaveMark stores a mark.
func (s Storage) SaveMark(ctx context.Context, websiteID, directoryID string, m Mark) error {
	res, err := s.DB.ExecContext(ctx, `
		INSERT INTO directory_mark (website_id, directory_id, state, day, note)
		SELECT id, ?, ?, ?, ? FROM website WHERE id = ?
		ON CONFLICT (website_id, directory_id) DO UPDATE SET state = excluded.state, day = excluded.day, note = excluded.note`,
		directoryID, m.State, m.Day, m.Note, websiteID)
	return store.One(res, err, "website.not_found")
}
