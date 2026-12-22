package store_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"

	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/store"
	"seoaio/desktop/internal/store/storetest"
)

func TestOpenTwiceKeepsData(t *testing.T) {
	// Vietnamese letters, spaces and signs that mean something in addresses.
	dir := filepath.Join(t.TempDir(), "Dữ liệu #1 50%?")
	db, err := store.Open(t.Context(), dir)
	require.NoError(t, err)
	_, err = db.Exec("INSERT INTO setting VALUES ('a', 'b')")
	require.NoError(t, err)
	require.NoError(t, db.Close())
	db, err = store.Open(t.Context(), dir)
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()
	var v string
	require.NoError(t, db.QueryRow("SELECT value FROM setting").Scan(&v))
	require.Equal(t, "b", v)
	require.FileExists(t, filepath.Join(dir, store.FileName))
}

func TestOnlyTheOwnerCanRead(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows keeps other accounts out of the profile directory itself")
	}
	dir := filepath.Join(t.TempDir(), "SEOAIO")
	db, err := store.Open(t.Context(), dir)
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()
	files, err := filepath.Glob(filepath.Join(dir, "*"))
	require.NoError(t, err)
	require.NotEmpty(t, files)
	for _, f := range append(files, dir) {
		info, err := os.Stat(f)
		require.NoError(t, err)
		require.Zero(t, info.Mode().Perm()&0o077, f)
	}
}

func TestNewerDatabaseIsLeftAlone(t *testing.T) {
	db, dir := storetest.Open(t)
	_, err := db.Exec("PRAGMA user_version = 999")
	require.NoError(t, err)
	require.NoError(t, db.Close())
	_, err = store.Open(t.Context(), dir)
	require.Equal(t, "store.newer", fault.CodeOf(err))
}

func TestDefaultDir(t *testing.T) {
	t.Setenv("SEOAIO_DATA_DIR", "")
	config, err := os.UserConfigDir()
	require.NoError(t, err)
	dir, err := store.DefaultDir()
	require.NoError(t, err)
	require.Equal(t, filepath.Join(config, "SEOAIO"), dir)
}
