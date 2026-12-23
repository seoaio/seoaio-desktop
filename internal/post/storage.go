package post

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/store"
)

// Storage is the Repository in the local database.
type Storage struct{ DB *sql.DB }

const columns = "id, site_id, title, body, link, link_text, tags, created_at, updated_at"

func scan(row interface{ Scan(...any) error }) (Post, error) {
	var p Post
	var tags string
	var created, updated int64
	if err := row.Scan(&p.ID, &p.SiteID, &p.Title, &p.Body, &p.Link, &p.LinkText, &tags, &created, &updated); err != nil {
		return Post{}, err
	}
	p.CreatedAt, p.UpdatedAt, p.Versions = time.UnixMilli(created).UTC(), time.UnixMilli(updated).UTC(), []Version{}
	return p, json.Unmarshal([]byte(tags), &p.Tags)
}

// List returns the posts for one website, the latest change first.
func (s Storage) List(ctx context.Context, siteID string) ([]Post, error) {
	rows, err := s.DB.QueryContext(ctx, "SELECT "+columns+" FROM post WHERE site_id = ? ORDER BY updated_at DESC, id", siteID)
	if err != nil {
		return nil, fmt.Errorf("list posts: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []Post{}
	for rows.Next() {
		p, err := scan(rows)
		if err != nil {
			return nil, fmt.Errorf("list posts: %w", err)
		}
		out = append(out, p)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, fmt.Errorf("list posts: %w", err)
	}
	for i := range out {
		if out[i].Versions, err = s.versions(ctx, out[i].ID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Get returns one post with its versions.
func (s Storage) Get(ctx context.Context, id string) (Post, error) {
	p, err := scan(s.DB.QueryRowContext(ctx, "SELECT "+columns+" FROM post WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return Post{}, fault.New("post.not_found")
	}
	if err != nil {
		return Post{}, fmt.Errorf("read post: %w", err)
	}
	p.Versions, err = s.versions(ctx, id)
	return p, err
}

func (s Storage) versions(ctx context.Context, postID string) ([]Version, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT v.website_id, v.intro, v.state, v.remote_url, v.sent_as, v.sent_at
		FROM post_version v JOIN website w ON w.id = v.website_id
		WHERE v.post_id = ? ORDER BY w.name COLLATE NOCASE, w.id`, postID)
	if err != nil {
		return nil, fmt.Errorf("read versions: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []Version{}
	for rows.Next() {
		var v Version
		var at sql.NullInt64
		if err := rows.Scan(&v.WebsiteID, &v.Intro, &v.State, &v.RemoteURL, &v.SentAs, &at); err != nil {
			return nil, fmt.Errorf("read versions: %w", err)
		}
		v.SentAt = store.Time(at)
		out = append(out, v)
	}
	return out, rows.Err()
}

// Save stores a post and exactly the versions it holds.
func (s Storage) Save(ctx context.Context, p Post) error {
	tags, err := json.Marshal(p.Tags)
	if err != nil {
		return fmt.Errorf("save post: %w", err)
	}
	return store.WithinTx(ctx, s.DB, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO post (id, site_id, title, body, link, link_text, tags, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (id) DO UPDATE SET title = excluded.title, body = excluded.body, link = excluded.link,
				link_text = excluded.link_text, tags = excluded.tags, updated_at = excluded.updated_at`,
			p.ID, p.SiteID, p.Title, p.Body, p.Link, p.LinkText, string(tags), p.CreatedAt.UnixMilli(), p.UpdatedAt.UnixMilli())
		if err != nil {
			return fmt.Errorf("save post: %w", err)
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM post_version WHERE post_id = ?", p.ID); err != nil {
			return fmt.Errorf("save versions: %w", err)
		}
		for _, v := range p.Versions {
			_, err := tx.ExecContext(ctx, `
				INSERT INTO post_version (post_id, website_id, intro, state, remote_url, sent_as, sent_at)
				VALUES (?, ?, ?, ?, ?, ?, ?)`, p.ID, v.WebsiteID, v.Intro, v.State, v.RemoteURL, v.SentAs, store.Millis(v.SentAt))
			if store.IsDuplicate(err) {
				return fault.New("post.website_twice")
			}
			if err != nil {
				return fmt.Errorf("save versions: %w", err)
			}
		}
		return nil
	})
}

// Delete removes a post with its versions.
func (s Storage) Delete(ctx context.Context, id string) error {
	res, err := s.DB.ExecContext(ctx, "DELETE FROM post WHERE id = ?", id)
	return store.One(res, err, "post.not_found")
}

// SaveOutcome notes what became of one version. The introduction may have been edited
// meanwhile and stays as it is.
func (s Storage) SaveOutcome(ctx context.Context, postID string, v Version) error {
	res, err := s.DB.ExecContext(ctx, `
		UPDATE post_version SET state = ?, remote_url = ?, sent_as = ?, sent_at = ?
		WHERE post_id = ? AND website_id = ?`, v.State, v.RemoteURL, v.SentAs, store.Millis(v.SentAt), postID, v.WebsiteID)
	return store.One(res, err, "post.website_not_chosen")
}
