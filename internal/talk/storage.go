package talk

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

const columns = "id, site_id, url, title, keyword, state, reply, created_at, updated_at"

func scan(row interface{ Scan(...any) error }) (Thread, error) {
	var t Thread
	var created, updated int64
	err := row.Scan(&t.ID, &t.SiteID, &t.URL, &t.Title, &t.Keyword, &t.State, &t.Reply, &created, &updated)
	t.CreatedAt, t.UpdatedAt = time.UnixMilli(created).UTC(), time.UnixMilli(updated).UTC()
	return t, err
}

// List returns the threads of one website: those to answer first, then the latest change first.
func (s Storage) List(ctx context.Context, siteID string) ([]Thread, error) {
	rows, err := s.DB.QueryContext(ctx, "SELECT "+columns+" FROM thread WHERE site_id = ? ORDER BY state <> 'to_answer', updated_at DESC, id", siteID)
	if err != nil {
		return nil, fmt.Errorf("list threads: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []Thread{}
	for rows.Next() {
		t, err := scan(rows)
		if err != nil {
			return nil, fmt.Errorf("list threads: %w", err)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// Get returns one thread.
func (s Storage) Get(ctx context.Context, id string) (Thread, error) {
	t, err := scan(s.DB.QueryRowContext(ctx, "SELECT "+columns+" FROM thread WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return Thread{}, fault.New("talk.not_found")
	}
	if err != nil {
		return Thread{}, fmt.Errorf("read thread: %w", err)
	}
	return t, nil
}

// Save adds or changes a thread.
func (s Storage) Save(ctx context.Context, t Thread) error {
	_, err := s.DB.ExecContext(ctx, `
		INSERT INTO thread (id, site_id, url, title, keyword, state, reply, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET url = excluded.url, title = excluded.title, keyword = excluded.keyword,
			state = excluded.state, reply = excluded.reply, updated_at = excluded.updated_at`,
		t.ID, t.SiteID, t.URL, t.Title, t.Keyword, t.State, t.Reply, t.CreatedAt.UnixMilli(), t.UpdatedAt.UnixMilli())
	if store.IsDuplicate(err) {
		return fault.New("talk.saved_already")
	}
	if err != nil {
		return fmt.Errorf("save thread: %w", err)
	}
	return nil
}

// Delete removes a thread.
func (s Storage) Delete(ctx context.Context, id string) error {
	res, err := s.DB.ExecContext(ctx, "DELETE FROM thread WHERE id = ?", id)
	return store.One(res, err, "talk.not_found")
}
