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

const accountColumns = "id, directory_id, login, email, note, password_set, joined, created_at, updated_at"

func scanAccount(row interface{ Scan(...any) error }) (Account, error) {
	var a Account
	var created, updated int64
	err := row.Scan(&a.ID, &a.DirectoryID, &a.Login, &a.Email, &a.Note, &a.PasswordSet, &a.Joined, &created, &updated)
	a.CreatedAt, a.UpdatedAt = time.UnixMilli(created).UTC(), time.UnixMilli(updated).UTC()
	return a, err
}

// Accounts lists the accounts of one website at one place, the first made first.
func (s Storage) Accounts(ctx context.Context, siteID, directoryID string) ([]Account, error) {
	rows, err := s.DB.QueryContext(ctx, "SELECT "+accountColumns+" FROM place_account WHERE site_id = ? AND directory_id = ? ORDER BY created_at, id",
		siteID, directoryID)
	if err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []Account{}
	for rows.Next() {
		a, err := scanAccount(rows)
		if err != nil {
			return nil, fmt.Errorf("list accounts: %w", err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// Account returns one account of a website.
func (s Storage) Account(ctx context.Context, siteID, id string) (Account, error) {
	a, err := scanAccount(s.DB.QueryRowContext(ctx, "SELECT "+accountColumns+" FROM place_account WHERE site_id = ? AND id = ?", siteID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Account{}, fault.New("directory.account_not_found")
	}
	if err != nil {
		return Account{}, fmt.Errorf("read account: %w", err)
	}
	return a, nil
}

// AccountCounts counts the accounts of one website by place.
func (s Storage) AccountCounts(ctx context.Context, siteID string) (map[string]AccountCount, error) {
	rows, err := s.DB.QueryContext(ctx, "SELECT directory_id, COUNT(*), SUM(joined) FROM place_account WHERE site_id = ? GROUP BY directory_id", siteID)
	if err != nil {
		return nil, fmt.Errorf("count accounts: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := map[string]AccountCount{}
	for rows.Next() {
		var id string
		var n AccountCount
		if err := rows.Scan(&id, &n.All, &n.Joined); err != nil {
			return nil, fmt.Errorf("count accounts: %w", err)
		}
		out[id] = n
	}
	return out, rows.Err()
}

// AddAccount stores a new account unless the website has most of them at the place already.
func (s Storage) AddAccount(ctx context.Context, siteID string, a Account, most int) error {
	err := store.WithinTx(ctx, s.DB, func(tx *sql.Tx) error {
		var n int
		err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM place_account WHERE site_id = ? AND directory_id = ?", siteID, a.DirectoryID).Scan(&n)
		if err != nil {
			return fmt.Errorf("count accounts: %w", err)
		}
		if n >= most {
			return errFull
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO place_account (id, site_id, directory_id, login, email, note, password_set, joined, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			a.ID, siteID, a.DirectoryID, a.Login, a.Email, a.Note, a.PasswordSet, a.Joined, a.CreatedAt.UnixMilli(), a.UpdatedAt.UnixMilli())
		return err
	})
	return accountError(err)
}

// UpdateAccount changes an account of a website.
func (s Storage) UpdateAccount(ctx context.Context, siteID string, a Account) error {
	res, err := s.DB.ExecContext(ctx, `
		UPDATE place_account SET login = ?, email = ?, note = ?, password_set = ?, updated_at = ? WHERE site_id = ? AND id = ?`,
		a.Login, a.Email, a.Note, a.PasswordSet, a.UpdatedAt.UnixMilli(), siteID, a.ID)
	return accountError(store.One(res, err, "directory.account_not_found"))
}

func accountError(err error) error {
	switch {
	case err == nil, errors.Is(err, errFull), fault.CodeOf(err) != "":
		return err
	case store.IsDuplicate(err):
		return fault.New("directory.account_known")
	}
	return fmt.Errorf("save account: %w", err)
}

// JoinAccount notes that an account of a website is at the place.
func (s Storage) JoinAccount(ctx context.Context, siteID, id string) error {
	if _, err := s.DB.ExecContext(ctx, "UPDATE place_account SET joined = 1 WHERE site_id = ? AND id = ?", siteID, id); err != nil {
		return fmt.Errorf("join account: %w", err)
	}
	return nil
}

// DeleteAccount forgets an account of a website.
func (s Storage) DeleteAccount(ctx context.Context, siteID, id string) error {
	res, err := s.DB.ExecContext(ctx, "DELETE FROM place_account WHERE site_id = ? AND id = ?", siteID, id)
	if err := store.One(res, err, "directory.account_not_found"); err != nil {
		if fault.CodeOf(err) != "" {
			return err
		}
		return fmt.Errorf("delete account: %w", err)
	}
	return nil
}

// AccountIDs lists the accounts at a place, of every website.
func (s Storage) AccountIDs(ctx context.Context, directoryID string) ([]string, error) {
	rows, err := s.DB.QueryContext(ctx, "SELECT id FROM place_account WHERE directory_id = ? ORDER BY id", directoryID)
	if err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("list accounts: %w", err)
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
