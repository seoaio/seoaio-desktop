// Package adopt moves what was kept before signing in to SEOAIO was required to a website on
// SEOAIO. It moves nothing by itself: the app shows the counts, and the person presses the button.
//
// Posts and conversations go to the website the person works on. A watched link goes to the
// website its address belongs to, or else to that one. The directory progress and the profile of
// a website of the person's own go to the website on SEOAIO with the same domain, or else to that
// one; what the destination has already stays.
package adopt

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"strings"

	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/store"
)

// Counts tells how much belongs to no website on SEOAIO yet.
type Counts struct {
	Posts   int `json:"posts"`
	Threads int `json:"threads"`
	Links   int `json:"links"`
	// Websites counts own websites with directory progress or a profile.
	Websites int `json:"websites"`
}

// Total is everything together.
func (c Counts) Total() int { return c.Posts + c.Threads + c.Links + c.Websites }

// Site is a website on SEOAIO.
type Site struct {
	ID     string
	Domain string
}

// Service reads and moves the rows.
type Service struct{ DB *sql.DB }

// The websites of the person's own that hold directory progress or a profile.
const withDirectoryData = `
	SELECT id, url FROM website w
	WHERE EXISTS (SELECT 1 FROM directory_mark m WHERE m.website_id = w.id)
		OR short_text <> '' OR long_text <> '' OR category <> '' OR email <> '' OR phone <> '' OR address <> '' OR logo_path <> ''`

// Count tells how much belongs to no website on SEOAIO yet.
func (s Service) Count(ctx context.Context) (Counts, error) {
	var c Counts
	err := s.DB.QueryRowContext(ctx, `
		SELECT (SELECT count(*) FROM post WHERE site_id = ''), (SELECT count(*) FROM thread WHERE site_id = ''),
			(SELECT count(*) FROM link WHERE site_id = ''), (SELECT count(*) FROM (`+withDirectoryData+`))`).
		Scan(&c.Posts, &c.Threads, &c.Links, &c.Websites)
	if err != nil {
		return Counts{}, fmt.Errorf("count earlier data: %w", err)
	}
	return c, nil
}

// Move gives everything that belongs to no website to one: to, or the site whose domain fits.
// It returns how much it moved. Rows that would repeat one of the destination are dropped.
func (s Service) Move(ctx context.Context, to string, sites []Site) (Counts, error) {
	if to == "" {
		return Counts{}, fault.New("seoaio.no_site")
	}
	before, err := s.Count(ctx)
	if err != nil {
		return Counts{}, err
	}
	err = store.WithinTx(ctx, s.DB, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "UPDATE post SET site_id = ? WHERE site_id = ''", to); err != nil {
			return fmt.Errorf("move posts: %w", err)
		}
		if err := moveThreads(ctx, tx, to); err != nil {
			return err
		}
		if err := moveLinks(ctx, tx, to, sites); err != nil {
			return err
		}
		return moveDirectoryData(ctx, tx, to, sites)
	})
	return before, err
}

func moveThreads(ctx context.Context, tx *sql.Tx, to string) error {
	if _, err := tx.ExecContext(ctx, "UPDATE OR IGNORE thread SET site_id = ? WHERE site_id = ''", to); err != nil {
		return fmt.Errorf("move threads: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM thread WHERE site_id = ''"); err != nil { // the destination has them
		return fmt.Errorf("move threads: %w", err)
	}
	return nil
}

func moveLinks(ctx context.Context, tx *sql.Tx, to string, sites []Site) error {
	found, err := pairs(ctx, tx, "SELECT id, target FROM link WHERE site_id = ''")
	if err != nil {
		return fmt.Errorf("read links: %w", err)
	}
	type move struct{ id, site string }
	moves := make([]move, 0, len(found))
	for _, f := range found {
		moves = append(moves, move{f[0], owner(f[1], sites, to)})
	}
	for _, m := range moves {
		if _, err := tx.ExecContext(ctx, "UPDATE OR IGNORE link SET site_id = ? WHERE id = ?", m.site, m.id); err != nil {
			return fmt.Errorf("move link: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM link WHERE site_id = ''"); err != nil {
		return fmt.Errorf("move links: %w", err)
	}
	return nil
}

func moveDirectoryData(ctx context.Context, tx *sql.Tx, to string, sites []Site) error {
	found, err := pairs(ctx, tx, withDirectoryData)
	if err != nil {
		return fmt.Errorf("read websites: %w", err)
	}
	owners := map[string]string{}
	for _, f := range found {
		owners[f[0]] = owner(f[1], sites, to)
	}
	for website, site := range owners {
		steps := []struct{ query, what string }{
			{`INSERT OR IGNORE INTO site_mark (site_id, directory_id, state, day, note)
				SELECT ?, directory_id, state, day, note FROM directory_mark WHERE website_id = ?`, "marks"},
			{`INSERT OR IGNORE INTO site_profile (site_id, short_text, long_text, category, email, phone, address, logo_path)
				SELECT ?, short_text, long_text, category, email, phone, address, logo_path FROM website
				WHERE id = ? AND (short_text <> '' OR long_text <> '' OR category <> '' OR email <> '' OR phone <> '' OR address <> '' OR logo_path <> '')`, "profile"},
		}
		for _, step := range steps {
			if _, err := tx.ExecContext(ctx, step.query, site, website); err != nil {
				return fmt.Errorf("move %s: %w", step.what, err)
			}
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM directory_mark WHERE website_id = ?", website); err != nil {
			return fmt.Errorf("move marks: %w", err)
		}
		_, err := tx.ExecContext(ctx, `UPDATE website SET short_text = '', long_text = '', category = '', email = '', phone = '',
			address = '', logo_path = '' WHERE id = ?`, website)
		if err != nil {
			return fmt.Errorf("move profile: %w", err)
		}
	}
	return nil
}

// owner is the site whose domain the address belongs to, also through a subdomain, or else
// fallback.
func owner(address string, sites []Site, fallback string) string {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil {
		return fallback
	}
	host := bare(u.Hostname())
	best, length := fallback, 0
	for _, s := range sites {
		d := bare(s.Domain)
		if d != "" && (host == d || strings.HasSuffix(host, "."+d)) && len(d) > length {
			best, length = s.ID, len(d)
		}
	}
	return best
}

// pairs reads the two columns of every row, all before anything else runs in the transaction.
func pairs(ctx context.Context, tx *sql.Tx, query string) (_ [][2]string, err error) {
	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer func() {
		if cerr := rows.Close(); err == nil {
			err = cerr
		}
	}()
	var all [][2]string
	for rows.Next() {
		var p [2]string
		if err := rows.Scan(&p[0], &p[1]); err != nil {
			return nil, err
		}
		all = append(all, p)
	}
	return all, rows.Err()
}

func bare(host string) string {
	return strings.TrimPrefix(strings.ToLower(strings.TrimSpace(host)), "www.")
}
