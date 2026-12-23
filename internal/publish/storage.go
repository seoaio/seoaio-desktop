package publish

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

func storeID() string { return store.NewID() }

const accountColumns = "id, kind, host, name, client, targets, created_at"

func scanAccount(row interface{ Scan(dest ...any) error }) (Account, error) {
	var a Account
	var targets string
	var at int64
	if err := row.Scan(&a.ID, &a.Kind, &a.Host, &a.Name, &a.Client, &targets, &at); err != nil {
		return Account{}, err
	}
	a.Targets = []Target{}
	if err := json.Unmarshal([]byte(targets), &a.Targets); err != nil {
		return Account{}, fmt.Errorf("read targets: %w", err)
	}
	a.CreatedAt = time.UnixMilli(at).UTC()
	return a, nil
}

func (s *Service) list(ctx context.Context) ([]Account, error) {
	rows, err := s.DB.QueryContext(ctx, "SELECT "+accountColumns+" FROM publish_account ORDER BY kind, host")
	if err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []Account{}
	for rows.Next() {
		a, err := scanAccount(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Service) account(ctx context.Context, where string, args ...any) (Account, error) {
	a, err := scanAccount(s.DB.QueryRowContext(ctx, "SELECT "+accountColumns+" FROM publish_account WHERE "+where, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return Account{}, fault.New("publish.no_account")
	}
	if err != nil {
		return Account{}, fmt.Errorf("read account: %w", err)
	}
	return a, nil
}

// keep stores an account in the place of an earlier one.
func (s *Service) keep(ctx context.Context, a Account, earlier string) error {
	targets, err := json.Marshal(a.Targets)
	if err != nil {
		return fmt.Errorf("keep account: %w", err)
	}
	return store.WithinTx(ctx, s.DB, func(tx *sql.Tx) error {
		if earlier != "" {
			if _, err := tx.ExecContext(ctx, "DELETE FROM publish_account WHERE id = ?", earlier); err != nil {
				return fmt.Errorf("replace account: %w", err)
			}
		}
		_, err := tx.ExecContext(ctx, "INSERT INTO publish_account ("+accountColumns+") VALUES (?, ?, ?, ?, ?, ?, ?)",
			a.ID, a.Kind, a.Host, a.Name, a.Client, string(targets), a.CreatedAt.UnixMilli())
		if err != nil {
			return fmt.Errorf("keep account: %w", err)
		}
		return nil
	})
}

func (s *Service) saveTargets(ctx context.Context, id string, list []Target) error {
	if id == "" {
		return nil
	}
	targets, err := json.Marshal(list)
	if err != nil {
		return fmt.Errorf("keep targets: %w", err)
	}
	_, err = s.DB.ExecContext(ctx, "UPDATE publish_account SET targets = ? WHERE id = ?", string(targets), id)
	if err != nil {
		return fmt.Errorf("keep targets: %w", err)
	}
	return nil
}

func (s *Service) remove(ctx context.Context, id string) error {
	res, err := s.DB.ExecContext(ctx, "DELETE FROM publish_account WHERE id = ?", id)
	return store.One(res, err, "publish.no_account")
}

const publicationQuery = `SELECT u.site_id, u.directory_id, u.post_id, p.title, u.state, u.account, u.target, u.url, u.note, u.expires, u.waiting, u.sent_at
	FROM publication u JOIN post p ON p.id = u.post_id`

func scanPublication(row interface{ Scan(dest ...any) error }) (Publication, error) {
	var p Publication
	var at int64
	if err := row.Scan(&p.SiteID, &p.DirectoryID, &p.PostID, &p.PostTitle, &p.State, &p.Account, &p.Target, &p.URL, &p.Note, &p.Expires, &p.Waiting, &at); err != nil {
		return Publication{}, err
	}
	p.SentAt = time.UnixMilli(at).UTC()
	return p, nil
}

func (s *Service) publication(ctx context.Context, siteID, directoryID, postID string) (Publication, error) {
	p, err := scanPublication(s.DB.QueryRowContext(ctx, publicationQuery+" WHERE u.site_id = ? AND u.directory_id = ? AND u.post_id = ?", siteID, directoryID, postID))
	if errors.Is(err, sql.ErrNoRows) {
		return Publication{}, fault.New("publish.not_found")
	}
	if err != nil {
		return Publication{}, fmt.Errorf("read publication: %w", err)
	}
	return p, nil
}

func (s *Service) publications(ctx context.Context, siteID, directoryID string) ([]Publication, error) {
	rows, err := s.DB.QueryContext(ctx, publicationQuery+" WHERE u.site_id = ? AND u.directory_id = ? ORDER BY u.sent_at DESC", siteID, directoryID)
	if err != nil {
		return nil, fmt.Errorf("list publications: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []Publication{}
	for rows.Next() {
		p, err := scanPublication(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Service) keepPublication(ctx context.Context, p Publication) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO publication (site_id, directory_id, post_id, state, account, target, url, note, expires, waiting, sent_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (site_id, directory_id, post_id) DO UPDATE SET state = excluded.state, account = excluded.account,
		target = excluded.target, url = excluded.url, note = excluded.note, expires = excluded.expires, waiting = excluded.waiting,
		sent_at = excluded.sent_at`,
		p.SiteID, p.DirectoryID, p.PostID, p.State, p.Account, p.Target, p.URL, p.Note, p.Expires, p.Waiting, p.SentAt.UnixMilli())
	if err != nil {
		return fmt.Errorf("keep publication: %w", err)
	}
	return nil
}

func (s *Service) forget(ctx context.Context, p Publication) error {
	_, err := s.DB.ExecContext(ctx, "DELETE FROM publication WHERE site_id = ? AND directory_id = ? AND post_id = ?", p.SiteID, p.DirectoryID, p.PostID)
	if err != nil {
		return fmt.Errorf("forget publication: %w", err)
	}
	return nil
}
