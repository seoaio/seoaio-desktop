package website_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/secret/secrettest"
	"seoaio/desktop/internal/store/storetest"
	"seoaio/desktop/internal/website"
	"seoaio/desktop/internal/wordpress"
	"seoaio/desktop/internal/wordpress/wptest"
)

func service(t *testing.T) (*website.Service, *secrettest.Vault) {
	db, _ := storetest.Open(t)
	vault := &secrettest.Vault{}
	return &website.Service{Repo: website.Storage{DB: db}, Vault: vault, Tester: wordpress.Client{}}, vault
}

func blog() website.Input {
	return website.Input{Name: "Blog", URL: "Example.com/blog/", Kind: website.WordPress, Username: "an", Password: "secret words"}
}

func code(t *testing.T, want string, err error) {
	t.Helper()
	require.Equal(t, want, fault.CodeOf(err), "%v", err)
}

func TestSaveWordPress(t *testing.T) {
	s, vault := service(t)
	w, err := s.Save(t.Context(), blog())
	require.NoError(t, err)
	require.Equal(t, "https://example.com/blog", w.URL)
	require.True(t, w.PasswordSet)
	require.Equal(t, 1, vault.Len())

	// Renaming needs no password.
	in := blog()
	in.ID, in.Name, in.Password = w.ID, "Neu", ""
	w, err = s.Save(t.Context(), in)
	require.NoError(t, err)
	require.Equal(t, "Neu", w.Name)
	_, access, err := s.Access(t.Context(), w.ID)
	require.NoError(t, err)
	require.Equal(t, "secret words", access.Password.Reveal())
}

func TestStoredPasswordDoesNotMoveToAnotherServer(t *testing.T) {
	s, _ := service(t)
	w, err := s.Save(t.Context(), blog())
	require.NoError(t, err)
	for _, change := range []func(*website.Input){
		func(in *website.Input) { in.URL = "https://evil.example" },
		func(in *website.Input) { in.Username = "someone" },
	} {
		in := blog()
		in.ID, in.Password = w.ID, ""
		change(&in)
		_, err := s.Save(t.Context(), in)
		code(t, "website.needs_password", err)
	}
}

func TestSaveRefuses(t *testing.T) {
	s, vault := service(t)
	for want, change := range map[string]func(*website.Input){
		"website.needs_https":    func(in *website.Input) { in.URL = "http://example.com" },
		"website.needs_username": func(in *website.Input) { in.Username = " " },
		"website.needs_password": func(in *website.Input) { in.Password = "" },
		"website.unknown_kind":   func(in *website.Input) { in.Kind = "drupal" },
		"address.invalid":        func(in *website.Input) { in.URL = "ftp://example.com" },
		"website.not_found":      func(in *website.Input) { in.ID = "nope" },
	} {
		in := blog()
		change(&in)
		_, err := s.Save(t.Context(), in)
		code(t, want, err)
	}
	require.Zero(t, vault.Len())
}

func TestLockedKeychainStoresNothing(t *testing.T) {
	s, vault := service(t)
	vault.Broken = true
	_, err := s.Save(t.Context(), blog())
	code(t, "secret.unavailable", err)
	all, err := s.List(t.Context())
	require.NoError(t, err)
	require.Empty(t, all)
}

func TestPasswordGoesWithTheWebsite(t *testing.T) {
	s, vault := service(t)
	w, err := s.Save(t.Context(), blog())
	require.NoError(t, err)
	in := blog()
	in.ID, in.Kind, in.PostURL = w.ID, website.Other, "example.com/new"
	w, err = s.Save(t.Context(), in)
	require.NoError(t, err)
	require.False(t, w.PasswordSet)
	require.Equal(t, "https://example.com/new", w.PostURL)
	require.Zero(t, vault.Len())
	_, _, err = s.Access(t.Context(), w.ID)
	code(t, "website.not_wordpress", err)

	again, err := s.Save(t.Context(), blog())
	require.NoError(t, err)
	require.NoError(t, s.Delete(t.Context(), again.ID))
	require.Zero(t, vault.Len())
	code(t, "website.not_found", s.Delete(t.Context(), again.ID))
}

func TestProfile(t *testing.T) {
	s, _ := service(t)
	w, err := s.Save(t.Context(), blog())
	require.NoError(t, err)
	p := website.Profile{Short: "ngắn", Long: "dài", Category: "SEO", Email: "a@example.com", Phone: "1", Address: "Hà Nội", LogoPath: "/x/logo.png"}
	require.NoError(t, s.SaveProfile(t.Context(), w.ID, p))
	in := blog()
	in.ID = w.ID
	_, err = s.Save(t.Context(), in)
	require.NoError(t, err)
	got, err := s.Get(t.Context(), w.ID)
	require.NoError(t, err)
	require.Equal(t, p, got.Profile)
	code(t, "website.not_found", s.SaveProfile(t.Context(), "nope", p))
	code(t, "website.short_too_long", s.SaveProfile(t.Context(), w.ID, website.Profile{Short: strings.Repeat("ă", 501)}))
}

func TestConnection(t *testing.T) {
	wp := wptest.New(t)
	s, _ := service(t)
	in := website.Input{URL: wp.URL, Kind: website.WordPress, Username: wptest.Username, Password: wptest.Password}
	_, err := s.Save(t.Context(), in)
	code(t, "website.needs_https", err)

	in.URL = strings.Replace(wp.URL, "http://", "https://", 1)
	w, err := s.Save(t.Context(), in)
	require.NoError(t, err)
	_, err = s.Test(t.Context(), w.ID)
	code(t, "address.private", err)
	require.Empty(t, wp.Requests())

	in.ID, in.URL, in.AllowLocal = w.ID, wp.URL, true
	_, err = s.Save(t.Context(), in)
	require.NoError(t, err)
	me, err := s.Test(t.Context(), w.ID)
	require.NoError(t, err)
	require.Equal(t, website.Account{Name: "Biên tập", CanPublish: true}, me)
	require.Empty(t, wp.Writes())
	hosts, err := s.LocalHosts(t.Context())
	require.NoError(t, err)
	require.Equal(t, []string{wp.Listener.Addr().String()}, hosts)

	in.Password = "wrong"
	_, err = s.Save(t.Context(), in)
	require.NoError(t, err)
	_, err = s.Test(t.Context(), w.ID)
	code(t, "wordpress.sign_in", err)
}
