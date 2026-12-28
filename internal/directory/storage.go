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

const columns = "id, name, url, kind, category, country, language, price, note"

func scan(row interface{ Scan(...any) error }) (Directory, error) {
	d := Directory{Own: true, Format: Plain}
	return d, row.Scan(&d.ID, &d.Name, &d.URL, &d.Kind, &d.Category, &d.Country, &d.Language, &d.Price, &d.Note)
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
		INSERT INTO own_directory (id, name, url, kind, category, country, language, price, note, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET name = excluded.name, url = excluded.url, kind = excluded.kind, category = excluded.category,
			country = excluded.country, language = excluded.language, price = excluded.price, note = excluded.note`,
		d.ID, d.Name, d.URL, d.Kind, d.Category, d.Country, d.Language, d.Price, d.Note, time.Now().UnixMilli())
	if store.IsDuplicate(err) {
		return fault.New("directory.known")
	}
	if err != nil {
		return fmt.Errorf("save directory: %w", err)
	}
	return nil
}

// Delete removes a directory, its marks and its accounts.
func (s Storage) Delete(ctx context.Context, id string) error {
	return store.WithinTx(ctx, s.DB, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, "DELETE FROM own_directory WHERE id = ?", id)
		if err := store.One(res, err, "directory.not_found"); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM directory_mark WHERE directory_id = ?", id); err != nil {
			return fmt.Errorf("delete marks: %w", err)
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM site_mark WHERE directory_id = ?", id); err != nil {
			return fmt.Errorf("delete marks: %w", err)
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM place_account WHERE directory_id = ?", id); err != nil {
			return fmt.Errorf("delete accounts: %w", err)
		}
		return nil
	})
}

// Marks returns the marks of one website on SEOAIO by directory.
func (s Storage) Marks(ctx context.Context, siteID string) (map[string]Mark, error) {
	rows, err := s.DB.QueryContext(ctx, "SELECT directory_id, state, day FROM site_mark WHERE site_id = ?", siteID)
	if err != nil {
		return nil, fmt.Errorf("list marks: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := map[string]Mark{}
	for rows.Next() {
		var id string
		var m Mark
		if err := rows.Scan(&id, &m.State, &m.Day); err != nil {
			return nil, fmt.Errorf("list marks: %w", err)
		}
		out[id] = m
	}
	return out, rows.Err()
}

// SaveMark stores a mark.
func (s Storage) SaveMark(ctx context.Context, siteID, directoryID string, m Mark) error {
	_, err := s.DB.ExecContext(ctx, `
		INSERT INTO site_mark (site_id, directory_id, state, day) VALUES (?, ?, ?, ?)
		ON CONFLICT (site_id, directory_id) DO UPDATE SET state = excluded.state, day = excluded.day`,
		siteID, directoryID, m.State, m.Day)
	if err != nil {
		return fmt.Errorf("save mark: %w", err)
	}
	return nil
}

// Profile returns the profile of one website on SEOAIO, empty when there is none yet.
func (s Storage) Profile(ctx context.Context, siteID string) (Profile, error) {
	var p Profile
	err := s.DB.QueryRowContext(ctx, `
		SELECT short_text, long_text, category, email, phone, address, logo_path, contact FROM site_profile WHERE site_id = ?`, siteID).
		Scan(&p.Short, &p.Long, &p.Category, &p.Email, &p.Phone, &p.Address, &p.LogoPath, &p.Contact)
	if errors.Is(err, sql.ErrNoRows) {
		return Profile{}, nil
	}
	if err != nil {
		return Profile{}, fmt.Errorf("read profile: %w", err)
	}
	return p, nil
}

// SaveProfile stores the profile of one website on SEOAIO.
func (s Storage) SaveProfile(ctx context.Context, siteID string, p Profile) error {
	_, err := s.DB.ExecContext(ctx, `
		INSERT INTO site_profile (site_id, short_text, long_text, category, email, phone, address, logo_path, contact)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (site_id) DO UPDATE SET short_text = excluded.short_text, long_text = excluded.long_text,
			category = excluded.category, email = excluded.email, phone = excluded.phone, address = excluded.address,
			logo_path = excluded.logo_path, contact = excluded.contact`,
		siteID, p.Short, p.Long, p.Category, p.Email, p.Phone, p.Address, p.LogoPath, p.Contact)
	if err != nil {
		return fmt.Errorf("save profile: %w", err)
	}
	return nil
}
