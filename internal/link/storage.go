package link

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

const columns = "id, site_id, source, target, note, anchor, state, misses, problem, checked_at, lost_at, created_at"

func scan(row interface{ Scan(...any) error }) (Link, error) {
	var l Link
	var checked, lost sql.NullInt64
	var created int64
	err := row.Scan(&l.ID, &l.SiteID, &l.Source, &l.Target, &l.Note, &l.Anchor, &l.State, &l.Misses, &l.Problem, &checked, &lost, &created)
	l.CheckedAt, l.LostAt, l.CreatedAt = store.Time(checked), store.Time(lost), time.UnixMilli(created).UTC()
	return l, err
}

// Add stores links and returns how many were new.
func (s Storage) Add(ctx context.Context, links []Link) (int, error) {
	added := 0
	err := store.WithinTx(ctx, s.DB, func(tx *sql.Tx) error {
		for _, l := range links {
			res, err := tx.ExecContext(ctx, `
				INSERT INTO link (id, site_id, source, target, note, state, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT (site_id, source, target) DO NOTHING`, l.ID, l.SiteID, l.Source, l.Target, l.Note, l.State, l.CreatedAt.UnixMilli())
			if err != nil {
				return fmt.Errorf("add link: %w", err)
			}
			n, err := res.RowsAffected()
			if err != nil {
				return fmt.Errorf("add link: %w", err)
			}
			added += int(n)
		}
		return nil
	})
	return added, err
}

// List returns the links of one website: lost ones first, then the latest first.
func (s Storage) List(ctx context.Context, siteID string) ([]Link, error) {
	rows, err := s.DB.QueryContext(ctx, "SELECT "+columns+" FROM link WHERE site_id = ? ORDER BY state <> 'lost', created_at DESC, id", siteID)
	if err != nil {
		return nil, fmt.Errorf("list links: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []Link{}
	for rows.Next() {
		l, err := scan(rows)
		if err != nil {
			return nil, fmt.Errorf("list links: %w", err)
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// Get returns one link.
func (s Storage) Get(ctx context.Context, id string) (Link, error) {
	l, err := scan(s.DB.QueryRowContext(ctx, "SELECT "+columns+" FROM link WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return Link{}, fault.New("link.not_found")
	}
	if err != nil {
		return Link{}, fmt.Errorf("read link: %w", err)
	}
	return l, nil
}

// SaveCheck stores the result of a check.
func (s Storage) SaveCheck(ctx context.Context, l Link) error {
	res, err := s.DB.ExecContext(ctx, `
		UPDATE link SET anchor = ?, state = ?, misses = ?, problem = ?, checked_at = ?, lost_at = ? WHERE id = ?`,
		l.Anchor, l.State, l.Misses, l.Problem, store.Millis(l.CheckedAt), store.Millis(l.LostAt), l.ID)
	return store.One(res, err, "link.not_found")
}

// Delete removes a link.
func (s Storage) Delete(ctx context.Context, id string) error {
	res, err := s.DB.ExecContext(ctx, "DELETE FROM link WHERE id = ?", id)
	return store.One(res, err, "link.not_found")
}
