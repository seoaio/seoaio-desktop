// Package storetest opens databases for tests.
package storetest

import (
	"database/sql"
	"testing"

	"seoaio/desktop/internal/store"
)

// Open returns an empty database in a temporary directory, and that directory.
func Open(t testing.TB) (*sql.DB, string) {
	t.Helper()
	dir := t.TempDir()
	db, err := store.Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db, dir
}
