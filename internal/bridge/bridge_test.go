package bridge

import (
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"seoaio/desktop/internal/directory"
	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/link"
	"seoaio/desktop/internal/post"
	"seoaio/desktop/internal/secret/secrettest"
	"seoaio/desktop/internal/settings"
	"seoaio/desktop/internal/store/storetest"
	"seoaio/desktop/internal/talk"
	"seoaio/desktop/internal/website"
	"seoaio/desktop/internal/wordpress/wptest"
)

// fakeHost stands in for the window.
type fakeHost struct {
	ctx    context.Context
	opened []string
	file   string
	events int
}

func (h *fakeHost) Context() context.Context                     { return h.ctx }
func (h *fakeHost) Browse(address string)                        { h.opened = append(h.opened, address) }
func (h *fakeHost) PickFile(string, File) (string, error)        { return h.file, nil }
func (h *fakeHost) SaveFile(_, _ string, _ File) (string, error) { return h.file, nil }
func (h *fakeHost) Emit(string, any)                             { h.events++ }
func (h *fakeHost) OpenFolder(dir string) error                  { h.opened = append(h.opened, dir); return nil }

func start(t *testing.T) (Bound, *fakeHost, string) {
	t.Helper()
	db, dir := storetest.Open(t)
	h := &fakeHost{ctx: t.Context()}
	return New(db, dir, &secrettest.Vault{}, h), h, dir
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
// for one reviewed batch. SEOAIO.SignIn and SignOut change only the key of this app.
func TestWhatTheInterfaceCanCall(t *testing.T) {
	want := []string{
		"App.Info", "App.Open", "App.OpenDataDir", "App.SaveSettings", "App.Settings",
		"Directories.Delete", "Directories.Export", "Directories.Import", "Directories.List", "Directories.Save", "Directories.SaveMark",
		"Links.Add", "Links.Check", "Links.CheckAll", "Links.Delete", "Links.List", "Links.StopChecking",
		"Posts.Delete", "Posts.List", "Posts.MarkPlaced", "Posts.Prepare", "Posts.Review", "Posts.Save", "Posts.Send",
		"SEOAIO.CancelSignIn", "SEOAIO.ReviewLinks", "SEOAIO.SendLinks", "SEOAIO.SignIn", "SEOAIO.SignOut", "SEOAIO.Status",
		"Talks.Build", "Talks.Delete", "Talks.Languages", "Talks.List", "Talks.Save",
		"Websites.Delete", "Websites.List", "Websites.PickLogo", "Websites.Save", "Websites.SaveProfile", "Websites.Test",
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
	links := reflect.TypeOf((*SEOAIO).SendLinks)
	require.Equal(t, 2, links.NumIn(), "only the token of a review")
	require.Equal(t, reflect.String, links.In(1).Kind())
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

	all, err := b.Websites.List()
	require.NoError(t, err)
	shown, err := json.Marshal([]any{all, r, w})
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
	}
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
	list, err := b.Talks.Build(talk.Query{Keyword: "cà phê (rang) ~ 100%", Language: "vi"})
	require.NoError(t, err)
	for _, s := range list {
		require.NoError(t, b.App.Open(s.URL))
	}
	// Wails 2.17 silently opens nothing when an address holds one of these characters.
	refused := regexp.MustCompile("[;\\|`$\\\\<>*{}\\[\\]()~! \\t\\n\\r]|[^\\x21-\\x7e]")
	require.Len(t, h.opened, len(list)+1)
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
