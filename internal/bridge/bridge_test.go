package bridge

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	goruntime "runtime"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"seoaio/desktop/internal/directory"
	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/link"
	"seoaio/desktop/internal/post"
	"seoaio/desktop/internal/secret"
	"seoaio/desktop/internal/secret/secrettest"
	"seoaio/desktop/internal/settings"
	"seoaio/desktop/internal/store/storetest"
	"seoaio/desktop/internal/update"
	"seoaio/desktop/internal/website"
	"seoaio/desktop/internal/wordpress/wptest"
)

// fakeHost stands in for the window.
type fakeHost struct {
	ctx    context.Context
	opened []string
	file   string
	events int
	quit   int
	copied string
}

func (h *fakeHost) Context() context.Context                     { return h.ctx }
func (h *fakeHost) Browse(address string)                        { h.opened = append(h.opened, address) }
func (h *fakeHost) PickFile(string, File) (string, error)        { return h.file, nil }
func (h *fakeHost) SaveFile(_, _ string, _ File) (string, error) { return h.file, nil }
func (h *fakeHost) Emit(string, any)                             { h.events++ }
func (h *fakeHost) OpenFolder(dir string) error                  { h.opened = append(h.opened, dir); return nil }
func (h *fakeHost) Quit()                                        { h.quit++ }
func (h *fakeHost) Copy(text secret.Text) error                  { h.copied = text.Reveal(); return nil }

// start opens the app signed in to a workspace, working for the website s1.
func start(t *testing.T) (Bound, *fakeHost, string) {
	t.Helper()
	b, h, dir, _ := open(t, true)
	return b, h, dir
}

// open opens the app, signed out or working for s1.
func open(t *testing.T, signedIn bool) (Bound, *fakeHost, string, *sql.DB) {
	t.Helper()
	db, dir := storetest.Open(t)
	h := &fakeHost{ctx: t.Context()}
	b := New(db, dir, &secrettest.Vault{}, h)
	if !signedIn {
		return b, h, dir, db
	}
	for _, q := range []string{
		`INSERT INTO seoaio_account (id, server, workspace_id, workspace_name, device, signed_in_at, site_id) VALUES (1, 'https://seoaio.example', 'ws1', 'W', 'D', 1, 's1')`,
		`INSERT INTO seoaio_site (id, name, domain, position) VALUES ('s1', 'Đồi Gió', 'doigio.vn', 0), ('s2', 'Blog', 'blog.vn', 1)`,
	} {
		_, err := db.ExecContext(t.Context(), q)
		require.NoError(t, err)
	}
	return b, h, dir, db
}

// Posts, conversations, links and directories belong to a website on SEOAIO: without one they
// cannot be reached.
func TestNothingWithoutAWebsite(t *testing.T) {
	b, _, _, _ := open(t, false)
	for name, call := range map[string]func() error{
		"Posts.List": func() error { _, err := b.Posts.List(); return err },
		"Posts.Save": func() error { _, err := b.Posts.Save(post.Input{Title: "x"}); return err },
		"Links.Add": func() error {
			_, err := b.Links.Add([]link.NewLink{{Source: "https://a.vn", Target: "https://b.vn"}})
			return err
		},
		"Links.Check":           func() error { _, err := b.Links.CheckAll(); return err },
		"Dirs.List":             func() error { _, err := b.Directories.List(); return err },
		"Assistants.Chat":       func() error { _, err := b.Assistants.Chat("claude", Message{Text: "x"}); return err },
		"Assistants.Rules":      func() error { _, err := b.Assistants.Rules(); return err },
		"Assistants.SaveRules":  func() error { return b.Assistants.SaveRules("x") },
		"Assistants.WriteDraft": func() error { _, err := b.Assistants.WriteDraft("claude", "how-kteam", "", ""); return err },
		"Dirs.Profile":          func() error { _, err := b.Directories.Profile(); return err },
	} {
		require.Equal(t, "seoaio.not_signed_in", fault.CodeOf(call()), name)
	}
	b2, _, _, db := open(t, true)
	_, err := db.ExecContext(t.Context(), "UPDATE seoaio_account SET site_id = ''")
	require.NoError(t, err)
	_, err = b2.Posts.List()
	require.Equal(t, "seoaio.no_site", fault.CodeOf(err))
}

// The app shows the version of its release: a tag is published only when it equals
// info.productVersion in wails.json.
func TestVersionIsTheOneOfTheRelease(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "wails.json"))
	require.NoError(t, err)
	var project struct {
		Info struct {
			ProductVersion string `json:"productVersion"`
		} `json:"info"`
	}
	require.NoError(t, json.Unmarshal(data, &project))
	require.Equal(t, project.Info.ProductVersion, Version)
}

// Every method the interface can call is listed here. Before a new one is added, answer:
// can it send anything? Posts.Send may, for one post and one website, and SEOAIO.SendLinks,
// for one reviewed batch, and Publish.Send, for one reviewed text and one place of the catalog.
// Publish.Connect may, when the person connects an account there. SEOAIO.SignIn and SignOut
// change only the key of this app.
// App.CheckUpdate only reads the list of releases on GitHub; App.InstallUpdate reads it again
// and installs the newest release, from GitHub, when its signature is right. SEOAIO.Overview
// only reads the workspace; ChooseSite and Adopt change only this computer. Assistants start
// an AI tool of the person, which sends the material of one text to its maker.
func TestWhatTheInterfaceCanCall(t *testing.T) {
	want := []string{
		"App.CheckUpdate", "App.Info", "App.InstallUpdate", "App.Open", "App.OpenDataDir", "App.SaveSettings", "App.Settings",
		"Assistants.CancelSignIn", "Assistants.Chat", "Assistants.ChooseProfile", "Assistants.List", "Assistants.Rules", "Assistants.SaveRules", "Assistants.SignIn", "Assistants.Stop", "Assistants.WriteDraft",
		"Directories.Accounts", "Directories.CopyPassword", "Directories.Delete", "Directories.DeleteAccount", "Directories.Export", "Directories.Import",
		"Directories.List", "Directories.NewPassword", "Directories.PickLogo", "Directories.Profile", "Directories.Register", "Directories.Save", "Directories.SaveAccount",
		"Directories.SaveMark", "Directories.SaveProfile",
		"Links.Add", "Links.Check", "Links.CheckAll", "Links.Delete", "Links.List", "Links.StopChecking",
		"Posts.Delete", "Posts.List", "Posts.MarkPlaced", "Posts.Prepare", "Posts.Review", "Posts.Save", "Posts.Send",
		"Publish.Accounts", "Publish.Ask", "Publish.Connect", "Publish.Disconnect", "Publish.Kinds", "Publish.Place", "Publish.Publications", "Publish.Review",
		"Publish.Send", "Publish.Targets",
		"SEOAIO.Adopt", "SEOAIO.CancelSignIn", "SEOAIO.ChooseSite", "SEOAIO.Drafts", "SEOAIO.EditDraft", "SEOAIO.Overview", "SEOAIO.OwnDraft", "SEOAIO.ReviewDraft", "SEOAIO.ReviewLinks",
		"SEOAIO.SendLinks", "SEOAIO.SignIn", "SEOAIO.SignOut", "SEOAIO.Status", "SEOAIO.WaitDraft", "SEOAIO.WriteDraft",
		"Websites.Delete", "Websites.List", "Websites.Save", "Websites.Test",
	}
	b, _, _ := start(t)
	got := []string{}
	for _, part := range b.All() {
		typ := reflect.TypeOf(part)
		for i := range typ.NumMethod() {
			got = append(got, typ.Elem().Name()+"."+typ.Method(i).Name)
		}
	}
	sort.Strings(got)
	require.Equal(t, want, got)

	send := reflect.TypeOf((*Posts).Send)
	for i := 1; i < send.NumIn(); i++ {
		require.Equal(t, reflect.String, send.In(i).Kind(), "one post, one website: no lists")
	}
	out := reflect.TypeOf((*Publish).Send)
	require.Equal(t, 5, out.NumIn(), "a token, a place, a post and a target")
	for i := 1; i < out.NumIn(); i++ {
		require.Equal(t, reflect.String, out.In(i).Kind(), "one post, one place: no lists")
	}
	links := reflect.TypeOf((*SEOAIO).SendLinks)
	require.Equal(t, 2, links.NumIn(), "only the token of a review")
	require.Equal(t, reflect.String, links.In(1).Kind())
	write := reflect.TypeOf((*SEOAIO).WriteDraft)
	require.Equal(t, 5, write.NumIn(), "the token of a review, one place, one post and the wish")
	for i := 1; i < write.NumIn(); i++ {
		require.Equal(t, reflect.String, write.In(i).Kind())
	}
}

type fakeUpdates struct{ current, system string }

func (f *fakeUpdates) Check(_ context.Context, current, system string) (update.Release, error) {
	f.current, f.system = current, system
	return update.Release{Current: current, Latest: "9.9.9", Newer: true}, nil
}

// The check compares the releases with this app, built for this system.
func TestCheckUpdateNamesThisApp(t *testing.T) {
	b, _, _ := start(t)
	fake := &fakeUpdates{}
	b.App.updates = fake
	got, err := b.App.CheckUpdate()
	require.NoError(t, err)
	require.True(t, got.Newer)
	require.Equal(t, Version, fake.current)
	require.Equal(t, goruntime.GOOS, fake.system)
	_, real := New(nil, "", &secrettest.Vault{}, &fakeHost{}).App.updates.(update.Checker)
	require.True(t, real, "the app asks GitHub")
}

type fakeInstalls struct {
	got      []update.Release
	started  []string
	failWith error
	restart  error
}

func (f *fakeInstalls) Install(_ context.Context, r update.Release) (string, error) {
	f.got = append(f.got, r)
	return "/Applications/SEOAIO Desktop.app", f.failWith
}

func (f *fakeInstalls) Restart(start string) error {
	f.started = append(f.started, start)
	return f.restart
}

// The newest release is installed after a check of its own, then started, and this copy quits.
func TestInstallUpdate(t *testing.T) {
	b, h, _ := start(t)
	installs := &fakeInstalls{}
	b.App.updates, b.App.installs = &fakeUpdates{}, installs
	require.NoError(t, b.App.InstallUpdate())
	require.Equal(t, "9.9.9", installs.got[0].Latest)
	require.Equal(t, []string{"/Applications/SEOAIO Desktop.app"}, installs.started)
	require.Equal(t, 1, h.quit)

	// When it fails, nothing starts and this copy goes on.
	installs.failWith = fault.New("update.bad_signature", "9.9.9")
	require.Equal(t, "update.bad_signature", fault.CodeOf(b.App.InstallUpdate()))
	require.Len(t, installs.started, 1)
	installs.failWith, installs.restart = nil, errors.New("no open")
	require.Equal(t, "update.restart", fault.CodeOf(b.App.InstallUpdate()))
	require.Equal(t, 1, h.quit)

	// Nothing newer: nothing is installed.
	b.App.updates = upToDate{}
	installs.got = nil
	require.Equal(t, "update.none", fault.CodeOf(b.App.InstallUpdate()))
	require.Empty(t, installs.got)
	_, real := New(nil, "", &secrettest.Vault{}, &fakeHost{}).App.installs.(update.Installer)
	require.True(t, real)
}

type upToDate struct{}

func (upToDate) Check(_ context.Context, current, _ string) (update.Release, error) {
	return update.Release{Current: current, Latest: current}, nil
}

func TestFromWebsiteToSentPostThroughTheInterface(t *testing.T) {
	b, _, _ := start(t)
	wp := wptest.New(t)
	w, err := b.Websites.Save(website.Input{URL: wp.URL, Kind: website.WordPress, Username: wptest.Username, Password: wptest.Password, AllowLocal: true})
	require.NoError(t, err)
	p, err := b.Posts.Save(post.Input{Title: "T", Body: "B", Versions: []post.VersionInput{{WebsiteID: w.ID}}})
	require.NoError(t, err)
	r, err := b.Posts.Review(p.ID, w.ID, "draft")
	require.NoError(t, err)
	require.Empty(t, wp.Writes())
	_, err = b.Posts.Send("", p.ID, w.ID, "draft")
	require.Equal(t, "confirm.missing", fault.CodeOf(err))
	require.Empty(t, wp.Writes())
	v, err := b.Posts.Send(r.Token, p.ID, w.ID, "draft")
	require.NoError(t, err)
	require.Equal(t, post.Sent, v.State)
	require.Len(t, wp.Writes(), 1)
}

func TestPasswordIsOnlyInTheKeychain(t *testing.T) {
	var log bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil))) // also catches the log package
	defer slog.SetDefault(old)

	b, h, dir := start(t)
	wp := wptest.New(t)
	in := website.Input{URL: wp.URL, Kind: website.WordPress, Username: wptest.Username, Password: wptest.Password, AllowLocal: true}
	w, err := b.Websites.Save(in)
	require.NoError(t, err)
	_, err = b.Websites.Test(w.ID)
	require.NoError(t, err)
	p, err := b.Posts.Save(post.Input{Title: "T", Body: "B", Versions: []post.VersionInput{{WebsiteID: w.ID}}})
	require.NoError(t, err)
	r, err := b.Posts.Review(p.ID, w.ID, "draft")
	require.NoError(t, err)
	_, err = b.Posts.Send(r.Token, p.ID, w.ID, "draft")
	require.NoError(t, err)
	_, err = b.Directories.Save(directory.Input{URL: "https://a.example"})
	require.NoError(t, err)
	h.file = filepath.Join(dir, "export.csv")
	_, err = b.Directories.Export("")
	require.NoError(t, err)
	// The password of an account at a place goes to the keychain, and from there only to the
	// clipboard.
	const placePassword = "Gió-đồi-2026!"
	account, err := b.Directories.SaveAccount(directory.AccountInput{DirectoryID: "dev-community", Login: "doigio", Password: placePassword})
	require.NoError(t, err)
	require.True(t, account.PasswordSet)
	accounts, err := b.Directories.Accounts("dev-community")
	require.NoError(t, err)
	require.NoError(t, b.Directories.CopyPassword(account.ID))
	require.Equal(t, placePassword, h.copied)

	all, err := b.Websites.List()
	require.NoError(t, err)
	shown, err := json.Marshal([]any{all, r, w, account, accounts})
	require.NoError(t, err)
	seen := map[string][]byte{"log": log.Bytes(), "interface": shown}
	require.NoError(t, filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		seen[path], err = os.ReadFile(path)
		return err
	}))
	require.GreaterOrEqual(t, len(seen), 4) // database, its journal, export
	for where, data := range seen {
		require.NotContains(t, string(data), wptest.Password, where)
		require.NotContains(t, string(data), "ZWRpdG9y", where) // "editor:…" as it is sent
		require.NotContains(t, string(data), placePassword, where)
	}
}

// Accounts at places belong to the website the app works for. A free plan keeps one at each
// place, a paid plan more.
func TestAccountsAtPlaces(t *testing.T) {
	b, h, _, db := open(t, true)
	first, err := b.Directories.SaveAccount(directory.AccountInput{DirectoryID: "dev-community", Login: "doigio", Email: "lan@doigio.vn"})
	require.NoError(t, err)
	require.False(t, first.PasswordSet)
	require.Equal(t, "directory.no_password", fault.CodeOf(b.Directories.CopyPassword(first.ID)))
	_, err = b.Directories.SaveAccount(directory.AccountInput{DirectoryID: "dev-community", Login: "doigio-2"})
	require.Equal(t, "directory.accounts_need_paid_plan", fault.CodeOf(err))

	_, err = db.ExecContext(t.Context(), "UPDATE seoaio_account SET plan_code = 'growth', plan_name = 'Growth', plan_paid = 1")
	require.NoError(t, err)
	second, err := b.Directories.SaveAccount(directory.AccountInput{DirectoryID: "dev-community", Login: "doigio-2", Password: "x7#Kp"})
	require.NoError(t, err)
	list, err := b.Directories.List()
	require.NoError(t, err)
	for _, e := range list {
		if e.ID == "dev-community" {
			require.Equal(t, 2, e.Accounts)
		}
	}

	// Another website of the workspace sees none of them.
	_, err = db.ExecContext(t.Context(), "UPDATE seoaio_account SET site_id = 's2'")
	require.NoError(t, err)
	others, err := b.Directories.Accounts("dev-community")
	require.NoError(t, err)
	require.Empty(t, others)
	require.Equal(t, "directory.account_not_found", fault.CodeOf(b.Directories.CopyPassword(second.ID)))
	require.Equal(t, "directory.account_not_found", fault.CodeOf(b.Directories.DeleteAccount(second.ID)))

	_, err = db.ExecContext(t.Context(), "UPDATE seoaio_account SET site_id = 's1'")
	require.NoError(t, err)
	require.NoError(t, b.Directories.CopyPassword(second.ID))
	require.Equal(t, "x7#Kp", h.copied)
	require.NoError(t, b.Directories.DeleteAccount(second.ID))
	mine, err := b.Directories.Accounts("dev-community")
	require.NoError(t, err)
	require.Equal(t, []string{first.ID}, []string{mine[0].ID})
	require.Len(t, mine, 1)

	password, err := b.Directories.NewPassword()
	require.NoError(t, err)
	require.Len(t, password, 20)
}

type memoryLog struct{ bytes.Buffer }

func (m *memoryLog) Print(s string)   { m.WriteString(s) }
func (m *memoryLog) Trace(s string)   { m.WriteString(s) }
func (m *memoryLog) Debug(s string)   { m.WriteString(s) }
func (m *memoryLog) Info(s string)    { m.WriteString(s) }
func (m *memoryLog) Warning(s string) { m.WriteString(s) }
func (m *memoryLog) Error(s string)   { m.WriteString(s) }
func (m *memoryLog) Fatal(s string)   { m.WriteString(s) }

func TestWailsLogsNoCallContents(t *testing.T) {
	var out memoryLog
	q := Quiet{Out: &out}
	for _, write := range []func(string){q.Print, q.Trace, q.Debug, q.Info, q.Warning, q.Error, q.Fatal} {
		write(`process message error: C{"name":"bridge.Websites.Save","args":[{"password":"abcd"}]}`)
	}
	require.NotContains(t, out.String(), "abcd")
	require.Contains(t, out.String(), "error in the window layer")
}

func TestOpenOnlyWebAddresses(t *testing.T) {
	b, h, _ := start(t)
	for _, bad := range []string{"", "file:///etc/passwd", "javascript:alert(1)", "/Applications/Calculator.app", "mailto:a@b.c"} {
		require.Equal(t, "address.invalid", fault.CodeOf(b.App.Open(bad)), bad)
	}
	require.Empty(t, h.opened)

	require.NoError(t, b.App.Open("https://vi.wikipedia.org/wiki/Cà_phê_(cây)?q=a b;c&x=phê!#p"))
	require.NoError(t, b.App.Open("https://www.google.com/search?q=\"cà phê (rang)\" ~ 100%25 site:voz.vn|tinhte.vn"))
	// Wails 2.17 silently opens nothing when an address holds one of these characters.
	refused := regexp.MustCompile("[;\\|`$\\\\<>*{}\\[\\]()~! \\t\\n\\r]|[^\\x21-\\x7e]")
	require.Len(t, h.opened, 2)
	for _, address := range h.opened {
		require.False(t, refused.MatchString(address), address)
	}
	require.Equal(t, "https://vi.wikipedia.org/wiki/C%C3%A0_ph%C3%AA_%28c%C3%A2y%29?q=a%20b%3Bc&x=ph%C3%AA%21#p", h.opened[0])
}

func TestImportExportFiles(t *testing.T) {
	b, h, dir := start(t)
	got, err := b.Directories.Import("") // the person closed the dialog
	require.NoError(t, err)
	require.Nil(t, got)
	h.file = filepath.Join(dir, "missing.csv")
	_, err = b.Directories.Import("")
	require.Equal(t, "file.unreadable", fault.CodeOf(err))
	require.NoError(t, os.WriteFile(h.file, []byte("url\na.example\n"), 0o600))
	got, err = b.Directories.Import("")
	require.NoError(t, err)
	require.Equal(t, 1, got.Added)
	h.file = filepath.Join(dir, "no", "such", "folder.csv")
	_, err = b.Directories.Export("")
	require.Equal(t, "file.unwritable", fault.CodeOf(err))
}

func TestLinksAndSettings(t *testing.T) {
	b, h, dir := start(t)
	_, err := b.Links.Add([]link.NewLink{{Source: "http://127.0.0.1:1/", Target: "https://mine.example"}})
	require.NoError(t, err)
	n, err := b.Links.CheckAll()
	require.NoError(t, err)
	require.Equal(t, 1, n)
	require.Equal(t, 1, h.events)
	b.Links.StopChecking()
	list, err := b.Links.List()
	require.NoError(t, err)
	require.Equal(t, "address.private", list[0].Problem)

	require.NoError(t, b.App.SaveSettings(settings.Settings{Language: "en", Theme: "dark"}))
	require.Equal(t, Info{Version: Version, DataDir: dir}, b.App.Info())
	require.NoError(t, b.App.OpenDataDir())
	require.Equal(t, dir, h.opened[0])
}

func TestErrorsReachTheInterfaceAsCodes(t *testing.T) {
	require.Equal(t, fault.View{Code: "a.b", Args: []any{1}}, fault.Format(fault.New("a.b", 1).WithCause(os.ErrClosed)))
	require.Equal(t, fault.View{Code: "app.unexpected", Args: []any{}}, fault.Format(&fs.PathError{Path: "/Users/someone"}))
	require.False(t, strings.Contains(fault.Format(os.ErrClosed).Code, "closed"))
}
