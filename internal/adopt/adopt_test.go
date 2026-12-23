package adopt_test

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"seoaio/desktop/internal/adopt"
	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/store"
)

// version2 is a database of SEOAIO Desktop 1.0, before signing in was required, with some work.
func version2(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(dir, store.FileName))
	require.NoError(t, err)
	for _, name := range []string{"0001_start.sql", "0002_seoaio.sql"} {
		body, err := os.ReadFile(filepath.Join("..", "store", "migrations", name))
		require.NoError(t, err)
		_, err = db.Exec(string(body))
		require.NoError(t, err)
	}
	for _, q := range []string{
		"PRAGMA user_version = 2",
		`INSERT INTO website (id, name, url, kind, short_text, email, created_at) VALUES
			('w-shop', 'Shop', 'https://www.doigio.vn', 'other', 'Cà phê rang mộc', 'a@doigio.vn', 1),
			('w-blog', 'Blog', 'https://blog.example', 'wordpress', '', '', 1),
			('w-quiet', 'Quiet', 'https://quiet.example', 'other', '', '', 1)`,
		`INSERT INTO directory_mark (website_id, directory_id, state, day, note) VALUES
			('w-shop', 'd1', 'sent', '2026-12-20', 'đợi'), ('w-blog', 'd1', 'approved', '', ''), ('w-blog', 'd2', 'rejected', '', '')`,
		`INSERT INTO post (id, title, body, created_at, updated_at) VALUES ('p1', 'Bài', 'Nội dung', 1, 1)`,
		`INSERT INTO thread (id, url, title, state, created_at, updated_at) VALUES ('t1', 'https://voz.vn/t/1', 'Chủ đề', 'to_answer', 1, 1)`,
		`INSERT INTO link (id, source, target, created_at) VALUES
			('l1', 'https://forum.example/a', 'https://shop.doigio.vn/ca-phe', 1),
			('l2', 'https://forum.example/b', 'https://blog.vn/bai', 1),
			('l3', 'https://forum.example/c', 'https://elsewhere.example/', 1)`,
	} {
		_, err := db.Exec(q)
		require.NoError(t, err, q)
	}
	require.NoError(t, db.Close())
	return dir
}

// Everything kept by 1.0 survives the update and then moves to the websites on SEOAIO.
func TestEarlierWorkMovesToTheWebsites(t *testing.T) {
	db, err := store.Open(t.Context(), version2(t))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	s := adopt.Service{DB: db}

	got, err := s.Count(t.Context())
	require.NoError(t, err)
	require.Equal(t, adopt.Counts{Posts: 1, Threads: 1, Links: 3, Websites: 2}, got)
	require.Equal(t, 7, got.Total())

	// The person works on blog.vn; doigio.vn is another website of the workspace.
	sites := []adopt.Site{{ID: "s-blog", Domain: "blog.vn"}, {ID: "s-doigio", Domain: "doigio.vn"}}
	_, err = db.Exec(`INSERT INTO site_mark (site_id, directory_id, state) VALUES ('s-blog', 'd1', 'to_do')`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO thread (id, site_id, url, title, state, created_at, updated_at) VALUES ('t0', 's-blog', 'https://voz.vn/t/1', 'Đã có', 'answered', 1, 1)`)
	require.NoError(t, err)
	moved, err := s.Move(t.Context(), "s-blog", sites)
	require.NoError(t, err)
	require.Equal(t, got, moved)
	left, err := s.Count(t.Context())
	require.NoError(t, err)
	require.Zero(t, left.Total())

	one := func(q string, args ...any) string {
		t.Helper()
		var v string
		require.NoError(t, db.QueryRow(q, args...).Scan(&v), q)
		return v
	}
	require.Equal(t, "s-blog", one("SELECT site_id FROM post WHERE id = 'p1'"))
	require.Equal(t, "t0", one("SELECT group_concat(id) FROM thread"), "the website had this thread already")
	require.Equal(t, "s-doigio", one("SELECT site_id FROM link WHERE id = 'l1'"), "a subdomain of doigio.vn")
	require.Equal(t, "s-blog", one("SELECT site_id FROM link WHERE id = 'l2'"))
	require.Equal(t, "s-blog", one("SELECT site_id FROM link WHERE id = 'l3'"), "no website fits: the one being worked on")
	// The shop is www.doigio.vn: its profile and progress go there.
	require.Equal(t, "Cà phê rang mộc|a@doigio.vn", one("SELECT short_text || '|' || email FROM site_profile WHERE site_id = 's-doigio'"))
	require.Equal(t, "sent|2026-12-20|đợi", one("SELECT state || '|' || day || '|' || note FROM site_mark WHERE site_id = 's-doigio' AND directory_id = 'd1'"))
	// blog.example fits no website: the one being worked on, which keeps what it had.
	require.Equal(t, "d1:to_do,d2:rejected", one("SELECT group_concat(directory_id || ':' || state) FROM (SELECT * FROM site_mark WHERE site_id = 's-blog' ORDER BY directory_id)"))
	require.Equal(t, "0", one("SELECT count(*) FROM directory_mark"))
	require.Equal(t, "", one("SELECT short_text || email FROM website WHERE id = 'w-shop'"))

	again, err := s.Move(t.Context(), "s-blog", sites)
	require.NoError(t, err)
	require.Zero(t, again.Total())
	_, err = s.Move(t.Context(), "", sites)
	require.Equal(t, "seoaio.no_site", fault.CodeOf(err))
}
