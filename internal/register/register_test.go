package register

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"seoaio/desktop/internal/browser"
	"seoaio/desktop/internal/directory"
	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/secret/secrettest"
	"seoaio/desktop/internal/seoaio"
	"seoaio/desktop/internal/store/storetest"
)

type freePlan struct{}

func (freePlan) Paid(context.Context) (bool, error) { return false, nil }

// opener is a browser that only remembers what it was asked to open.
type opener struct{ pages []browser.Page }

func (o *opener) Open(_ context.Context, p browser.Page) (browser.Program, error) {
	o.pages = append(o.pages, p)
	return browser.Program{Name: "Google Chrome"}, nil
}

type texts struct{ list []seoaio.Draft }

func (t texts) Drafts(context.Context, string) ([]seoaio.Draft, error) { return t.list, nil }

type files struct{ set [][2]string }

func (f *files) SetFile(_ context.Context, selector, path string) error {
	f.set = append(f.set, [2]string{selector, path})
	return nil
}

var site = seoaio.Site{ID: "s1", Name: "Xưởng Đồi Gió", Domain: "doigio.vn", URL: "https://doigio.vn"}

var words = Words{Filled: "Đã điền {n} ô", Missing: "Còn {n} ô", Check: "Kiểm tra rồi bấm đăng ký.", Find: "Bấm nút được đánh dấu.", None: "Không thấy form."}

func service(t *testing.T) (*Service, *directory.Service, *secrettest.Vault, *opener) {
	t.Helper()
	db, _ := storetest.Open(t)
	vault := &secrettest.Vault{}
	places := &directory.Service{Repo: directory.Storage{DB: db}, Vault: vault, Plans: freePlan{}}
	o := &opener{}
	s := &Service{Browser: o, Places: places, Accounts: places, Profiles: places, Marks: places, Texts: texts{}, Now: time.Now}
	return s, places, vault, o
}

func logo(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "logo.png")
	require.NoError(t, os.WriteFile(path, []byte("\x89PNG\r\n\x1a\n"), 0o600))
	return path
}

// cardOf reads what the script was given.
func cardOf(t *testing.T, p browser.Page) card {
	t.Helper()
	i := strings.LastIndex(p.Script, "})(")
	require.Positive(t, i)
	var c card
	require.NoError(t, json.Unmarshal([]byte(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(p.Script[i+3:]), ")"))), &c))
	return c
}

func TestAPlaceOpensWithANewAccount(t *testing.T) {
	s, places, vault, o := service(t)
	ctx := t.Context()
	pic := logo(t)
	require.NoError(t, places.SaveProfile(ctx, "s1", directory.Profile{
		Short: "Cà phê rang xay.", Long: "Xưởng rang cà phê ở Đà Lạt.", Category: "Cà phê", Email: " lan@doigio.vn ", Phone: "0900 000 000", Address: "Đà Lạt", LogoPath: pic,
	}))

	got, err := s.Open(ctx, ctx, site, "trang-vang", "", How{}, words)
	require.NoError(t, err)
	require.True(t, got.Created)
	require.Equal(t, "Google Chrome", got.Browser)
	require.Equal(t, "xuongdoigio", got.Account.Login, "a name from the website, without accents")
	require.Equal(t, "lan@doigio.vn", got.Account.Email)
	require.True(t, got.Account.PasswordSet)
	require.False(t, got.Account.Joined, "not at the place until the form went out")
	require.Equal(t, 1, vault.Len(), "the password is in the keychain")
	password, err := places.Password(ctx, "s1", got.Account.ID)
	require.NoError(t, err)
	require.Len(t, password.Reveal(), 20)

	require.Len(t, o.pages, 1)
	p := o.pages[0]
	require.Equal(t, "https://www.yellowpages.vn/", p.URL)
	require.Equal(t, world, p.World)
	require.Equal(t, binding, p.Binding)
	require.NotContains(t, p.Script, "__CARD__")
	c := cardOf(t, p)
	require.Equal(t, card{
		Hosts: []string{"yellowpages.vn", "trangvangvietnam.com"}, Binding: binding, Login: "xuongdoigio", Email: "lan@doigio.vn", Username: "xuongdoigio", Password: password.Reveal(),
		Website: "https://doigio.vn", Name: "Xưởng Đồi Gió", Title: "Xưởng Đồi Gió", Short: "Cà phê rang xay.", Description: "Xưởng rang cà phê ở Đà Lạt.",
		Phone: "0900 000 000", Address: "Đà Lạt", Category: "Cà phê", Logo: true, Words: words,
	}, c)

	// The next time, the account is there: nothing new is made.
	again, err := s.Open(ctx, ctx, site, "trang-vang", "", How{}, words)
	require.NoError(t, err)
	require.False(t, again.Created)
	require.Equal(t, got.Account.ID, again.Account.ID)
	require.Equal(t, 1, vault.Len())

	// Signing in with it is another form; a new account has nothing to sign in to yet.
	_, err = s.Open(ctx, ctx, site, "trang-vang", "", How{SignIn: true}, words)
	require.NoError(t, err)
	require.False(t, cardOf(t, o.pages[1]).SignIn)
	require.True(t, cardOf(t, o.pages[2]).SignIn)
	first, err := s.Open(ctx, ctx, site, "dev-community", "", How{SignIn: true}, words)
	require.NoError(t, err)
	require.True(t, first.Created)
	require.False(t, cardOf(t, o.pages[3]).SignIn)

	_, err = s.Open(ctx, ctx, site, "trang-vang", "made-up", How{}, words)
	require.Equal(t, "directory.account_not_found", fault.CodeOf(err))
	_, err = s.Open(ctx, ctx, site, "nope", "", How{}, words)
	require.Equal(t, "directory.not_found", fault.CodeOf(err))
	_, err = s.Open(ctx, ctx, seoaio.Site{}, "trang-vang", "", How{}, words)
	require.Equal(t, "seoaio.no_site", fault.CodeOf(err))
}

func TestAnAccountNeedsAnEmail(t *testing.T) {
	s, places, _, o := service(t)
	ctx := t.Context()
	_, err := s.Open(ctx, ctx, site, "trang-vang", "", How{}, words)
	require.Equal(t, "register.no_email", fault.CodeOf(err))
	require.Empty(t, o.pages, "nothing opens")

	// An account the person made without an email or a password is used as it is.
	a, err := places.SaveAccount(ctx, "s1", directory.AccountInput{DirectoryID: "trang-vang", Login: "lan@doigio.vn"})
	require.NoError(t, err)
	got, err := s.Open(ctx, ctx, site, "trang-vang", a.ID, How{}, words)
	require.NoError(t, err)
	c := cardOf(t, o.pages[0])
	require.Empty(t, c.Password)
	require.Equal(t, "xuongdoigio", c.Username, "an email is no user name")
	require.Equal(t, "lan@doigio.vn", c.Login, "but it signs in")
	require.False(t, c.Logo)
	require.Equal(t, a.ID, got.Account.ID)
}

func TestTheTextOfTheAIGoesInTheForm(t *testing.T) {
	s, places, _, o := service(t)
	ctx := t.Context()
	require.NoError(t, places.SaveProfile(ctx, "s1", directory.Profile{Short: "Ngắn.", Long: "Dài.", Email: "lan@doigio.vn"}))
	s.Texts = texts{list: []seoaio.Draft{
		{State: seoaio.Failed, Title: "Hỏng", Body: "x"},
		{State: seoaio.Written, Title: "Cà phê Đà Lạt", Body: "<p>Rang <strong>mỗi ngày</strong>.</p><p>Giao tận nơi.</p>", Format: "html"},
	}}
	_, err := s.Open(ctx, ctx, site, "trang-vang", "", How{}, words)
	require.NoError(t, err)
	c := cardOf(t, o.pages[0])
	require.Equal(t, "Cà phê Đà Lạt", c.Title)
	require.Equal(t, "Rang mỗi ngày.\n\nGiao tận nơi.", c.Description, "a form takes plain text")
	require.Equal(t, "Ngắn.", c.Short)
}

func TestWhatTheScriptTells(t *testing.T) {
	s, places, _, o := service(t)
	ctx := t.Context()
	pic := logo(t)
	require.NoError(t, places.SaveProfile(ctx, "s1", directory.Profile{Email: "lan@doigio.vn", LogoPath: pic}))
	var changed []string
	s.Changed = func(id string) { changed = append(changed, id) }
	s.Now = func() time.Time { return time.Date(2026, 12, 23, 9, 0, 0, 0, time.Local) }
	_, err := s.Open(ctx, ctx, site, "trang-vang", "", How{}, words)
	require.NoError(t, err)
	told := o.pages[0].Told
	f := &files{}

	told(f, `{"kind":"logo"}`)
	require.Equal(t, [][2]string{{logoField, pic}}, f.set, "only the logo of the profile goes into the field")
	told(f, `nonsense`)
	told(f, `{"kind":"upload","path":"/etc/passwd"}`)
	require.Len(t, f.set, 1, "nothing else is put anywhere")

	told(f, `{"kind":"sent"}`)
	m, err := places.Mark(ctx, "s1", "trang-vang")
	require.NoError(t, err)
	require.Equal(t, directory.Mark{State: directory.Sent, Day: "2026-12-23"}, m)
	require.Equal(t, []string{"trang-vang"}, changed)

	// What the person noted later stays.
	require.NoError(t, places.SaveMark(ctx, "s1", "trang-vang", directory.Mark{State: directory.Approved, Day: "2026-12-24"}))
	told(f, `{"kind":"sent"}`)
	m, err = places.Mark(ctx, "s1", "trang-vang")
	require.NoError(t, err)
	require.Equal(t, directory.Approved, m.State)
	require.Len(t, changed, 2, "the account is at the place now: the list shows it")
	list, err := places.Accounts(ctx, "s1", "trang-vang")
	require.NoError(t, err)
	require.True(t, list[0].Joined)
}

func TestNamesAndSites(t *testing.T) {
	for want, s := range map[string]seoaio.Site{
		"xuongdoigio":          site,
		"caphe":                {Name: "Cà phê!", Domain: "x.vn"},
		"doigio":               {Name: "Gió", Domain: "doigio.vn"},
		"seoaio0199d1":         {ID: "0199d1c2-7b1a", Name: "Ê", Domain: "a.vn"},
		"abcdefghijklmnopqrst": {Name: "abcdefghijklmnopqrstuvwxyz"},
	} {
		require.Equal(t, want, username(s), s.Name)
	}
	require.Equal(t, []string{"yellowpages.vn", "trangvangvietnam.com"}, hosts(directory.Directory{URL: "https://www.yellowpages.vn/", Home: "https://shop.trangvangvietnam.com/"}))
	require.Equal(t, []string{"127.0.0.1"}, hosts(directory.Directory{URL: "http://127.0.0.1:8080/signup"}))
	require.Equal(t, []string{"lan.blogspot.com"}, hosts(directory.Directory{URL: "https://lan.blogspot.com/"}), "a site of its own under a shared domain")
	require.False(t, picture(""))
	require.False(t, picture("/etc/passwd"))
}
