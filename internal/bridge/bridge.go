package bridge

import (
	"context"
	"database/sql"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"seoaio/desktop/internal/confirm"
	"seoaio/desktop/internal/directory"
	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/link"
	"seoaio/desktop/internal/post"
	"seoaio/desktop/internal/secret"
	"seoaio/desktop/internal/seoaio"
	"seoaio/desktop/internal/settings"
	"seoaio/desktop/internal/talk"
	"seoaio/desktop/internal/website"
	"seoaio/desktop/internal/wordpress"
)

// Version of the app.
const Version = "1.0.1"

// Bound is what the interface can call.
type Bound struct {
	App         *App
	Websites    *Websites
	Posts       *Posts
	Talks       *Talks
	Directories *Directories
	Links       *Links
	SEOAIO      *SEOAIO
}

// All lists the parts for Wails.
func (b Bound) All() []any {
	return []any{b.App, b.Websites, b.Posts, b.Talks, b.Directories, b.Links, b.SEOAIO}
}

// New connects the usecases with the database, the keychain and the window.
func New(db *sql.DB, dataDir string, vault secret.Vault, host Host) Bound {
	sites := &website.Service{Repo: website.Storage{DB: db}, Vault: vault, Tester: wordpress.Client{}}
	links := &link.Service{Repo: link.Storage{DB: db}, Reader: link.Web{}, Sites: sites, Now: time.Now}
	looks := &settings.Service{DB: db}
	account := &seoaio.Service{DB: db, Vault: vault, API: seoaio.Client{}, Links: links, Desk: confirm.NewDesk(), Now: time.Now, Device: seoaio.DeviceName}
	return Bound{
		App:         &App{settings: looks, host: host, dataDir: dataDir},
		Websites:    &Websites{svc: sites, host: host},
		Posts:       &Posts{svc: &post.Service{Repo: post.Storage{DB: db}, Websites: sites, Blog: wordpress.Client{}, Desk: confirm.NewDesk()}, host: host},
		Talks:       &Talks{svc: &talk.Service{Repo: talk.Storage{DB: db}}, host: host},
		Directories: &Directories{svc: &directory.Service{Repo: directory.Storage{DB: db}}, host: host},
		Links:       &Links{svc: links, host: host},
		SEOAIO:      &SEOAIO{svc: account, settings: looks, host: host},
	}
}

// App offers settings and the way out to the browser.
type App struct {
	settings *settings.Service
	host     Host
	dataDir  string
}

// Info describes this installation.
type Info struct {
	Version string `json:"version"`
	DataDir string `json:"dataDir"`
}

// Info describes this installation.
func (a *App) Info() Info { return Info{Version: Version, DataDir: a.dataDir} }

// Settings returns how the person wants the app to look.
func (a *App) Settings() (settings.Settings, error) { return a.settings.Get(a.host.Context()) }

// SaveSettings stores how the person wants the app to look.
func (a *App) SaveSettings(in settings.Settings) error { return a.settings.Save(a.host.Context(), in) }

// Open opens a web address in the person's normal browser.
func (a *App) Open(address string) error { return openAddress(a.host, address) }

// OpenDataDir shows where the data is.
func (a *App) OpenDataDir() error { return a.host.OpenFolder(a.dataDir) }

// Websites offers the person's own websites.
type Websites struct {
	svc  *website.Service
	host Host
}

// List returns all websites.
func (w *Websites) List() ([]website.Website, error) { return w.svc.List(w.host.Context()) }

// Save adds or changes a website.
func (w *Websites) Save(in website.Input) (website.Website, error) {
	return w.svc.Save(w.host.Context(), in)
}

// SaveProfile stores what directories ask for.
func (w *Websites) SaveProfile(id string, p website.Profile) error {
	return w.svc.SaveProfile(w.host.Context(), id, p)
}

// Delete forgets a website and its password.
func (w *Websites) Delete(id string) error { return w.svc.Delete(w.host.Context(), id) }

// Test signs in to a WordPress website. It only reads.
func (w *Websites) Test(id string) (website.Account, error) { return w.svc.Test(w.host.Context(), id) }

// PickLogo asks for a picture and returns its path.
func (w *Websites) PickLogo(title string) (string, error) {
	return w.host.PickFile(title, File{"PNG, JPG, SVG, WebP", "*.png;*.jpg;*.jpeg;*.svg;*.webp"})
}

// Posts offers posts. Send is the only way out of the app, for one post to one website.
type Posts struct {
	svc  *post.Service
	host Host
}

// List returns all posts.
func (p *Posts) List() ([]post.Post, error) { return p.svc.List(p.host.Context()) }

// Save stores a post on this computer.
func (p *Posts) Save(in post.Input) (post.Post, error) { return p.svc.Save(p.host.Context(), in) }

// Delete forgets a post on this computer.
func (p *Posts) Delete(id string) error { return p.svc.Delete(p.host.Context(), id) }

// Prepare writes the post out for each website, ready to copy.
func (p *Posts) Prepare(id string) (post.Prepared, error) { return p.svc.Prepare(p.host.Context(), id) }

// Review shows what would be sent and hands out a token for exactly that.
func (p *Posts) Review(postID, websiteID, status string) (post.Review, error) {
	return p.svc.Review(p.host.Context(), postID, websiteID, wordpress.Status(status))
}

// Send creates one post on one website. It needs the token of an unchanged Review.
func (p *Posts) Send(token, postID, websiteID, status string) (post.Version, error) {
	return p.svc.Send(p.host.Context(), token, postID, websiteID, wordpress.Status(status))
}

// MarkPlaced notes that the person posted a version by hand.
func (p *Posts) MarkPlaced(postID, websiteID, address string) (post.Version, error) {
	return p.svc.MarkPlaced(p.host.Context(), postID, websiteID, address)
}

// Talks offers searches for conversations and saved threads.
type Talks struct {
	svc  *talk.Service
	host Host
}

// Languages lists the languages that searches can be built for.
func (*Talks) Languages() []string { return talk.Languages() }

// Build turns a keyword into addresses for the browser. Nothing is loaded.
func (*Talks) Build(q talk.Query) ([]talk.Search, error) { return talk.Build(q) }

// List returns all saved threads.
func (t *Talks) List() ([]talk.Thread, error) { return t.svc.List(t.host.Context()) }

// Save adds or changes a thread.
func (t *Talks) Save(in talk.Input) (talk.Thread, error) { return t.svc.Save(t.host.Context(), in) }

// Delete forgets a thread.
func (t *Talks) Delete(id string) error { return t.svc.Delete(t.host.Context(), id) }

// Directories offers the list of directories.
type Directories struct {
	svc  *directory.Service
	host Host
}

// List returns all directories with the marks of one website.
func (d *Directories) List(websiteID string) ([]directory.Entry, error) {
	return d.svc.List(d.host.Context(), websiteID)
}

// Save adds or changes a directory of the person's own.
func (d *Directories) Save(in directory.Input) (directory.Directory, error) {
	return d.svc.Save(d.host.Context(), in)
}

// Delete forgets a directory of the person's own.
func (d *Directories) Delete(id string) error { return d.svc.Delete(d.host.Context(), id) }

// SaveMark notes how far the person is with one website in one directory.
func (d *Directories) SaveMark(websiteID, directoryID string, m directory.Mark) error {
	return d.svc.SaveMark(d.host.Context(), websiteID, directoryID, m)
}

var csvFile = File{"CSV", "*.csv"}

// Import asks for a CSV file and reads it. It returns nil when the person changes their mind.
func (d *Directories) Import(title string) (*directory.Imported, error) {
	path, err := d.host.PickFile(title, csvFile)
	if err != nil || path == "" {
		return nil, err
	}
	f, err := os.Open(path) //nolint:gosec // G304: the person picked this file in the dialog of the system.
	if err != nil {
		return nil, fault.New("file.unreadable", filepath.Base(path)).WithCause(err)
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, directory.MaxCSV+1))
	if err != nil {
		return nil, fault.New("file.unreadable", filepath.Base(path)).WithCause(err)
	}
	out, err := d.svc.Import(d.host.Context(), data)
	return &out, err
}

// Export asks where to write the person's own directories and returns the path, or "".
func (d *Directories) Export(title string) (string, error) {
	data, err := d.svc.Export(d.host.Context())
	if err != nil {
		return "", err
	}
	path, err := d.host.SaveFile(title, "seoaio-directory.csv", csvFile)
	if err != nil || path == "" {
		return "", err
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", fault.New("file.unwritable", filepath.Base(path)).WithCause(err)
	}
	return path, nil
}

// Links offers the watched links.
type Links struct {
	svc  *link.Service
	host Host

	mu   sync.Mutex
	stop context.CancelFunc
}

// Progress of a check of all links.
type Progress struct {
	Done  int `json:"done"`
	Total int `json:"total"`
}

// ProgressEvent is sent to the interface after each link.
const ProgressEvent = "links:progress"

// List returns all links.
func (l *Links) List() ([]link.Link, error) { return l.svc.List(l.host.Context()) }

// Add starts watching links.
func (l *Links) Add(in []link.NewLink) (link.Added, error) { return l.svc.Add(l.host.Context(), in) }

// Delete stops watching a link.
func (l *Links) Delete(id string) error { return l.svc.Delete(l.host.Context(), id) }

// Check looks at one link now.
func (l *Links) Check(id string) (link.Link, error) { return l.svc.Check(l.host.Context(), id) }

// CheckAll looks at all links and returns how many it checked.
func (l *Links) CheckAll() (int, error) {
	ctx, cancel := context.WithCancel(l.host.Context())
	defer cancel()
	l.mu.Lock()
	if l.stop != nil {
		l.mu.Unlock()
		return 0, fault.New("link.check_running")
	}
	l.stop = cancel
	l.mu.Unlock()
	defer func() {
		l.mu.Lock()
		l.stop = nil
		l.mu.Unlock()
	}()
	return l.svc.CheckAll(ctx, func(done, total int) { l.host.Emit(ProgressEvent, Progress{Done: done, Total: total}) })
}

// StopChecking ends CheckAll. Links that are done keep their result.
func (l *Links) StopChecking() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.stop != nil {
		l.stop()
	}
}

// SEOAIO links the app with an account on the SEOAIO website. Signing in, sending reviewed
// links and signing out are the only calls that change something there.
type SEOAIO struct {
	svc      *seoaio.Service
	settings *settings.Service
	host     Host
}

func (s *SEOAIO) language() string {
	looks, err := s.settings.Get(s.host.Context())
	if err != nil {
		return ""
	}
	return looks.Language
}

// Status returns the account. It reads only this computer.
func (s *SEOAIO) Status() (seoaio.Account, error) { return s.svc.Status(s.host.Context()) }

// SignIn opens SEOAIO in the browser and waits until the person agrees there.
func (s *SEOAIO) SignIn(server string, allowLocal bool) (seoaio.Account, error) {
	return s.svc.SignIn(s.host.Context(), server, allowLocal, s.language(), func(address string) error {
		return openAddress(s.host, address)
	})
}

// CancelSignIn stops waiting for the browser.
func (s *SEOAIO) CancelSignIn() { s.svc.CancelSignIn() }

// ReviewLinks shows which watched links would go to which website on SEOAIO.
func (s *SEOAIO) ReviewLinks() (seoaio.Review, error) {
	return s.svc.ReviewLinks(s.host.Context(), s.language())
}

// SendLinks adds the reviewed links to SEOAIO. It needs the token of an unchanged review.
func (s *SEOAIO) SendLinks(token string) (seoaio.Sent, error) {
	return s.svc.SendLinks(s.host.Context(), token, s.language())
}

// SignOut gives the key back to SEOAIO and forgets it here.
func (s *SEOAIO) SignOut() (seoaio.SignedOut, error) {
	return s.svc.SignOut(s.host.Context(), s.language())
}
