package directory

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/secret/secrettest"
	"seoaio/desktop/internal/store/storetest"
)

type plan struct{ paid bool }

func (p *plan) Paid(context.Context) (bool, error) { return p.paid, nil }

// withAccounts returns the usecases with a keychain and a plan that a test can change.
func withAccounts(t *testing.T) (*Service, *secrettest.Vault, *plan) {
	t.Helper()
	db, _ := storetest.Open(t)
	vault, p := &secrettest.Vault{}, &plan{}
	return &Service{Repo: Storage{DB: db}, Vault: vault, Plans: p}, vault, p
}

const place = "dev-community"

func TestAccountsFollowThePlan(t *testing.T) {
	s, vault, p := withAccounts(t)
	ctx := t.Context()
	first, err := s.SaveAccount(ctx, "site-1", AccountInput{DirectoryID: place, Login: " doigio ", Email: "lan@doigio.vn", Password: "Mật-khẩu 1"})
	require.NoError(t, err)
	require.Equal(t, "doigio", first.Login)
	require.True(t, first.PasswordSet)
	password, err := s.Password(ctx, "site-1", first.ID)
	require.NoError(t, err)
	require.Equal(t, "Mật-khẩu 1", password.Reveal(), "a password is kept as typed, spaces too")

	// Free: one account at each place for each website.
	_, err = s.SaveAccount(ctx, "site-1", AccountInput{DirectoryID: place, Login: "doigio-2", Password: "x"})
	require.Equal(t, "directory.accounts_need_paid_plan", fault.CodeOf(err))
	require.Equal(t, 1, vault.Len(), "the password of the refused account is not kept")
	_, err = s.SaveAccount(ctx, "site-1", AccountInput{DirectoryID: "hashnode", Login: "doigio"})
	require.NoError(t, err, "another place")
	_, err = s.SaveAccount(ctx, "site-2", AccountInput{DirectoryID: place, Login: "doigio"})
	require.NoError(t, err, "another website")

	// Paid: more, up to a limit.
	p.paid = true
	_, err = s.SaveAccount(ctx, "site-1", AccountInput{DirectoryID: place, Login: "DOIGIO", Password: "x"})
	require.Equal(t, "directory.account_known", fault.CodeOf(err), "the same login, whatever the case")
	require.Equal(t, 1, vault.Len())
	for i := 2; i <= PaidAccounts; i++ {
		_, err = s.SaveAccount(ctx, "site-1", AccountInput{DirectoryID: place, Login: "doigio-" + strings.Repeat("x", i)})
		require.NoError(t, err)
	}
	_, err = s.SaveAccount(ctx, "site-1", AccountInput{DirectoryID: place, Login: "one-too-many"})
	require.Equal(t, "directory.too_many_accounts", fault.CodeOf(err))
	list, err := s.Accounts(ctx, "site-1", place)
	require.NoError(t, err)
	require.Len(t, list, PaidAccounts)
	require.Equal(t, first.ID, list[0].ID, "the first made first")

	// Back on a free plan, the accounts stay and can be changed, but no new one comes.
	p.paid = false
	_, err = s.SaveAccount(ctx, "site-1", AccountInput{ID: list[1].ID, Login: "renamed", Note: "Đăng ký bằng Google"})
	require.NoError(t, err)
	_, err = s.SaveAccount(ctx, "site-1", AccountInput{DirectoryID: place, Login: "new"})
	require.Equal(t, "directory.accounts_need_paid_plan", fault.CodeOf(err))
	entries, err := s.List(ctx, "site-1")
	require.NoError(t, err)
	counts := map[string]int{}
	for _, e := range entries {
		counts[e.ID] = e.Accounts
	}
	require.Equal(t, PaidAccounts, counts[place])
	require.Equal(t, 1, counts["hashnode"])
}

func TestEditingAnAccount(t *testing.T) {
	s, vault, _ := withAccounts(t)
	ctx := t.Context()
	a, err := s.SaveAccount(ctx, "site-1", AccountInput{DirectoryID: place, Login: "doigio", Password: "cũ"})
	require.NoError(t, err)

	// An empty password keeps the one before; the place stays the same.
	b, err := s.SaveAccount(ctx, "site-1", AccountInput{ID: a.ID, DirectoryID: "hashnode", Login: "doigio.vn", Email: "lan@doigio.vn"})
	require.NoError(t, err)
	require.Equal(t, place, b.DirectoryID)
	require.True(t, b.PasswordSet)
	require.Equal(t, a.CreatedAt, b.CreatedAt)
	password, err := s.Password(ctx, "site-1", a.ID)
	require.NoError(t, err)
	require.Equal(t, "cũ", password.Reveal())
	_, err = s.SaveAccount(ctx, "site-1", AccountInput{ID: a.ID, Login: "doigio.vn", Password: "mới"})
	require.NoError(t, err)
	password, err = s.Password(ctx, "site-1", a.ID)
	require.NoError(t, err)
	require.Equal(t, "mới", password.Reveal())

	// Only the website the account belongs to reaches it.
	_, err = s.SaveAccount(ctx, "site-2", AccountInput{ID: a.ID, Login: "x"})
	require.Equal(t, "directory.account_not_found", fault.CodeOf(err))
	_, err = s.Password(ctx, "site-2", a.ID)
	require.Equal(t, "directory.account_not_found", fault.CodeOf(err))
	require.Equal(t, "directory.account_not_found", fault.CodeOf(s.DeleteAccount(ctx, "site-2", a.ID)))

	require.NoError(t, s.DeleteAccount(ctx, "site-1", a.ID))
	require.Zero(t, vault.Len())
	require.Equal(t, "directory.account_not_found", fault.CodeOf(s.DeleteAccount(ctx, "site-1", a.ID)))
}

// A change that is refused leaves the keychain as it was.
func TestARefusedChangeKeepsThePassword(t *testing.T) {
	s, vault, p := withAccounts(t)
	ctx := t.Context()
	p.paid = true
	first, err := s.SaveAccount(ctx, "site-1", AccountInput{DirectoryID: place, Login: "doigio", Password: "thứ nhất"})
	require.NoError(t, err)
	second, err := s.SaveAccount(ctx, "site-1", AccountInput{DirectoryID: place, Login: "doigio-2", Password: "thứ hai"})
	require.NoError(t, err)
	third, err := s.SaveAccount(ctx, "site-1", AccountInput{DirectoryID: place, Login: "doigio-3"})
	require.NoError(t, err)
	require.Equal(t, 2, vault.Len())

	_, err = s.SaveAccount(ctx, "site-1", AccountInput{ID: second.ID, Login: "DoiGio", Password: "bị từ chối"})
	require.Equal(t, "directory.account_known", fault.CodeOf(err))
	password, err := s.Password(ctx, "site-1", second.ID)
	require.NoError(t, err)
	require.Equal(t, "thứ hai", password.Reveal())

	_, err = s.SaveAccount(ctx, "site-1", AccountInput{ID: third.ID, Login: first.Login, Password: "bị từ chối"})
	require.Equal(t, "directory.account_known", fault.CodeOf(err))
	require.Equal(t, 2, vault.Len(), "no password for an account that has none")
	_, err = s.Password(ctx, "site-1", third.ID)
	require.Equal(t, "directory.no_password", fault.CodeOf(err))
}

func TestAccountChecks(t *testing.T) {
	s, vault, _ := withAccounts(t)
	ctx := t.Context()
	for code, in := range map[string]AccountInput{
		"directory.needs_login":       {DirectoryID: place, Login: "  "},
		"directory.login_too_long":    {DirectoryID: place, Login: strings.Repeat("a", maxLogin+1)},
		"directory.bad_login":         {DirectoryID: place, Login: "a\nb"},
		"directory.bad_email":         {DirectoryID: place, Login: "a", Email: "Lan <lan@doigio.vn>"},
		"directory.note_too_long":     {DirectoryID: place, Login: "a", Note: strings.Repeat("a", maxNote+1)},
		"directory.password_too_long": {DirectoryID: place, Login: "a", Password: strings.Repeat("a", maxPassword+1)},
		"directory.bad_password":      {DirectoryID: place, Login: "a", Password: "a\tb"},
		"directory.not_found":         {DirectoryID: "made-up", Login: "a"},
		"directory.account_not_found": {ID: "made-up", Login: "a"},
	} {
		_, err := s.SaveAccount(ctx, "site-1", in)
		require.Equal(t, code, fault.CodeOf(err), code)
	}
	_, err := s.SaveAccount(ctx, "", AccountInput{DirectoryID: place, Login: "a"})
	require.Equal(t, "seoaio.no_site", fault.CodeOf(err))
	_, err = s.Accounts(ctx, "", place)
	require.Equal(t, "seoaio.no_site", fault.CodeOf(err))
	require.Zero(t, vault.Len())

	a, err := s.SaveAccount(ctx, "site-1", AccountInput{DirectoryID: place, Login: "a"})
	require.NoError(t, err)
	_, err = s.Password(ctx, "site-1", a.ID)
	require.Equal(t, "directory.no_password", fault.CodeOf(err))

	// A locked keychain keeps nothing.
	vault.Broken = true
	_, err = s.SaveAccount(ctx, "site-1", AccountInput{DirectoryID: "hashnode", Login: "a", Password: "x"})
	require.Equal(t, "secret.unavailable", fault.CodeOf(err))
	list, err := s.Accounts(ctx, "site-1", "hashnode")
	require.NoError(t, err)
	require.Empty(t, list)
}

// Removing a place of the person's own removes its accounts, of every website, and their
// passwords.
func TestDeletingAnOwnPlaceDeletesItsAccounts(t *testing.T) {
	s, vault, _ := withAccounts(t)
	ctx := t.Context()
	d, err := s.Save(ctx, Input{URL: "danhba.example"})
	require.NoError(t, err)
	for _, site := range []string{"site-1", "site-2"} {
		_, err := s.SaveAccount(ctx, site, AccountInput{DirectoryID: d.ID, Login: "doigio", Password: "x"})
		require.NoError(t, err)
	}
	kept, err := s.SaveAccount(ctx, "site-1", AccountInput{DirectoryID: place, Login: "doigio", Password: "x"})
	require.NoError(t, err)
	require.Equal(t, 3, vault.Len())

	require.NoError(t, s.Delete(ctx, d.ID))
	require.Equal(t, 1, vault.Len())
	for _, site := range []string{"site-1", "site-2"} {
		list, err := s.Accounts(ctx, site, d.ID)
		require.NoError(t, err)
		require.Empty(t, list)
	}
	_, err = s.Password(ctx, "site-1", kept.ID)
	require.NoError(t, err)
	require.Equal(t, "directory.not_found", fault.CodeOf(s.Delete(ctx, d.ID)))
}

func TestNewPassword(t *testing.T) {
	seen := map[string]bool{}
	for range 200 {
		p, err := NewPassword()
		require.NoError(t, err)
		require.Len(t, p, passwordLength)
		require.False(t, seen[p])
		seen[p] = true
		require.NotContains(t, p, "0")
		for _, set := range []string{lower, upper, digits, symbols} {
			require.True(t, strings.ContainsAny(p, set), p)
		}
		for _, r := range p {
			require.True(t, strings.ContainsRune(lower+upper+digits+symbols, r), p)
		}
	}
}
