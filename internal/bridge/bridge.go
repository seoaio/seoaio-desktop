package bridge

import (
	"context"
	"database/sql"
	"io"
	"os"
	"path/filepath"
	goruntime "runtime"
	"sync"
	"time"

	"seoaio/desktop/internal/adopt"
	"seoaio/desktop/internal/assistant"
	"seoaio/desktop/internal/browser"
	"seoaio/desktop/internal/confirm"
	"seoaio/desktop/internal/directory"
	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/link"
	"seoaio/desktop/internal/post"
	"seoaio/desktop/internal/publish"
	"seoaio/desktop/internal/register"
	"seoaio/desktop/internal/secret"
	"seoaio/desktop/internal/seoaio"
	"seoaio/desktop/internal/settings"
	"seoaio/desktop/internal/update"
	"seoaio/desktop/internal/website"
	"seoaio/desktop/internal/wordpress"
)

// Version of the app.
const Version = "1.5.3"

// Bound is what the interface can call.
type Bound struct {
	App         *App
	Websites    *Websites
	Posts       *Posts
	Directories *Directories
	Links       *Links
	SEOAIO      *SEOAIO
	Publish     *Publish
	Assistants  *Assistants
}

// All lists the parts for Wails.
func (b Bound) All() []any {
	return []any{b.App, b.Websites, b.Posts, b.Directories, b.Links, b.SEOAIO, b.Publish, b.Assistants}
}

// New connects the usecases with the database, the keychain and the window.
func New(db *sql.DB, dataDir string, vault secret.Vault, host Host) Bound {
	sites := &website.Service{Repo: website.Storage{DB: db}, Vault: vault, Tester: wordpress.Client{}}
	links := &link.Service{Repo: link.Storage{DB: db}, Reader: link.Web{}, Sites: sites, Now: time.Now}
	looks := &settings.Service{DB: db}
	posts := &post.Service{Repo: post.Storage{DB: db}, Websites: sites, Blog: wordpress.Client{}, Desk: confirm.NewDesk()}
	places := &directory.Service{Repo: directory.Storage{DB: db}, Vault: vault}
	home, _ := os.UserHomeDir() // without one, only the usual folders of programs are searched
	tools := &assistant.Service{DB: db, Dir: filepath.Join(dataDir, "Writer"), Home: home}
	account := &seoaio.Service{
		DB: db, Vault: vault, API: seoaio.Client{}, Links: links, Earlier: adopt.Service{DB: db}, Places: places, Posts: posts, Profiles: places, Tools: tools,
		Desk: confirm.NewDesk(), Now: time.Now, Device: seoaio.DeviceName,
	}
	places.Plans, places.Person = account, account // each needs the other
	out := &publish.Service{
		DB: db, Vault: vault, Remote: publish.Client{}, Desk: confirm.NewDesk(), Places: places, Drafts: account, Posts: posts, Marks: places, Now: time.Now,
	}
	return Bound{
		App:      &App{settings: looks, host: host, dataDir: dataDir, updates: update.Checker{}, installs: update.Installer{}},
		Websites: &Websites{svc: sites, host: host},
		Posts:    &Posts{svc: posts, host: host, scope: account},
		Directories: &Directories{svc: places, host: host, scope: account, settings: looks, signup: &register.Service{
			Browser: &browser.Browser{Dir: filepath.Join(dataDir, "Browser")}, Places: places, Accounts: places, Profiles: places, Marks: places, Texts: account,
			Now: time.Now, Changed: func(id string) { host.Emit("directories:changed", id) },
		}},
		Links:      &Links{svc: links, host: host, scope: account},
		SEOAIO:     &SEOAIO{svc: account, settings: looks, host: host},
		Publish:    &Publish{svc: out, host: host},
		Assistants: &Assistants{svc: tools, account: account, host: host},
	}
}

// Scope is the website on SEOAIO that the app works for. Posts, conversations, links and the
// progress in directories belong to it; without it they cannot be reached.
type Scope interface {
	Site(ctx context.Context) (seoaio.Site, error)
}

func siteID(ctx context.Context, s Scope) (string, error) {
	site, err := s.Site(ctx)
	return site.ID, err
}

// Updates reads which releases of the app exist.
type Updates interface {
	Check(ctx context.Context, current, system string) (update.Release, error)
}

// Installs puts a release in the place of this app and starts it.
type Installs interface {
	Install(ctx context.Context, r update.Release) (string, error)
	Restart(start string) error
}

// App offers settings, the way out to the browser, the check for a new version and its
// installation.
type App struct {
	settings *settings.Service
	host     Host
	dataDir  string
	updates  Updates
	installs Installs
	// installing lets one installation run at a time.
	installing sync.Mutex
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

// CheckUpdate asks GitHub for the newest release. It only reads; the interface calls it when the
// app starts and when the person asks, never on a timer.
func (a *App) CheckUpdate() (update.Release, error) {
	return a.updates.Check(a.host.Context(), Version, goruntime.GOOS)
}

// InstallUpdate puts the newest release in the place of this app, starts it and quits. It reads
// the list of releases again, so the interface cannot name what is installed. When it fails,
// this app stays as it was.
func (a *App) InstallUpdate() error {
	if !a.installing.TryLock() {
		return fault.New("update.busy")
	}
	defer a.installing.Unlock()
	ctx := a.host.Context()
	r, err := a.updates.Check(ctx, Version, goruntime.GOOS)
	if err != nil {
		return err
	}
	if !r.Newer {
		return fault.New("update.none")
	}
	start, err := a.installs.Install(ctx, r)
	if err != nil {
		return err
	}
	if err := a.installs.Restart(start); err != nil {
		return fault.New("update.restart", r.Latest).WithCause(err)
	}
	a.host.Quit()
	return nil
}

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

// Delete forgets a website and its password.
func (w *Websites) Delete(id string) error { return w.svc.Delete(w.host.Context(), id) }

// Test signs in to a WordPress website. It only reads.
func (w *Websites) Test(id string) (website.Account, error) { return w.svc.Test(w.host.Context(), id) }

// Posts offers posts. Send is the only way out of the app, for one post to one website.
type Posts struct {
	svc   *post.Service
	host  Host
	scope Scope
}

// List returns the posts for the website the app works for.
func (p *Posts) List() ([]post.Post, error) {
	site, err := siteID(p.host.Context(), p.scope)
	if err != nil {
		return nil, err
	}
	return p.svc.List(p.host.Context(), site)
}

// Save stores a post for the website the app works for, on this computer.
func (p *Posts) Save(in post.Input) (post.Post, error) {
	site, err := siteID(p.host.Context(), p.scope)
	if err != nil {
		return post.Post{}, err
	}
	return p.svc.Save(p.host.Context(), site, in)
}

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

// Directories offers the list of directories.
type Directories struct {
	svc      *directory.Service
	host     Host
	scope    Scope
	signup   *register.Service
	settings *settings.Service
}

// List returns all directories with the marks of the website the app works for.
func (d *Directories) List() ([]directory.Entry, error) {
	site, err := siteID(d.host.Context(), d.scope)
	if err != nil {
		return nil, err
	}
	return d.svc.List(d.host.Context(), site)
}

// Save adds or changes a directory of the person's own.
func (d *Directories) Save(in directory.Input) (directory.Directory, error) {
	return d.svc.Save(d.host.Context(), in)
}

// Delete forgets a directory of the person's own.
func (d *Directories) Delete(id string) error { return d.svc.Delete(d.host.Context(), id) }

// SaveMark notes how far the website the app works for is in one directory.
func (d *Directories) SaveMark(directoryID string, m directory.Mark) error {
	site, err := siteID(d.host.Context(), d.scope)
	if err != nil {
		return err
	}
	return d.svc.SaveMark(d.host.Context(), site, directoryID, m)
}

// Profile returns what directories ask for, for the website the app works for.
func (d *Directories) Profile() (directory.Profile, error) {
	site, err := siteID(d.host.Context(), d.scope)
	if err != nil {
		return directory.Profile{}, err
	}
	return d.svc.Profile(d.host.Context(), site)
}

// SaveProfile stores what directories ask for, for the website the app works for.
func (d *Directories) SaveProfile(p directory.Profile) error {
	site, err := siteID(d.host.Context(), d.scope)
	if err != nil {
		return err
	}
	return d.svc.SaveProfile(d.host.Context(), site, p)
}

// PickLogo asks for a picture and returns its path.
func (d *Directories) PickLogo(title string) (string, error) {
	return d.host.PickFile(title, File{"PNG, JPG, SVG, WebP", "*.png;*.jpg;*.jpeg;*.svg;*.webp"})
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

// Accounts lists the accounts of the website the app works for at one place.
func (d *Directories) Accounts(directoryID string) ([]directory.Account, error) {
	site, err := siteID(d.host.Context(), d.scope)
	if err != nil {
		return nil, err
	}
	return d.svc.Accounts(d.host.Context(), site, directoryID)
}

// SaveAccount adds or changes an account of the website the app works for at a place.
func (d *Directories) SaveAccount(in directory.AccountInput) (directory.Account, error) {
	site, err := siteID(d.host.Context(), d.scope)
	if err != nil {
		return directory.Account{}, err
	}
	return d.svc.SaveAccount(d.host.Context(), site, in)
}

// DeleteAccount forgets an account and its password.
func (d *Directories) DeleteAccount(id string) error {
	site, err := siteID(d.host.Context(), d.scope)
	if err != nil {
		return err
	}
	return d.svc.DeleteAccount(d.host.Context(), site, id)
}

// CopyPassword puts the password of an account on the clipboard. It never reaches the
// interface.
func (d *Directories) CopyPassword(id string) error {
	site, err := siteID(d.host.Context(), d.scope)
	if err != nil {
		return err
	}
	password, err := d.svc.Password(d.host.Context(), site, id)
	if err != nil {
		return err
	}
	return d.host.Copy(password)
}

// Register opens a place in the browser of SEOAIO and fills in its form for the website the app
// works for, with its account there: the one chosen, the first, or a new one with a strong
// password. With signIn it fills in the sign-in form instead. The person sends the
// form in the browser, or the app does when they turned AutoSend on.
func (d *Directories) Register(directoryID, accountID string, signIn bool, words register.Words) (register.Result, error) {
	ctx := d.host.Context()
	site, err := d.scope.Site(ctx)
	if err != nil {
		return register.Result{}, err
	}
	looks, err := d.settings.Get(ctx)
	if err != nil {
		return register.Result{}, err
	}
	return d.signup.Open(ctx, ctx, site, directoryID, accountID, register.How{SignIn: signIn, Auto: looks.AutoSend}, words)
}

// NewPassword makes a strong password for a new account.
func (d *Directories) NewPassword() (string, error) { return directory.NewPassword() }

// Links offers the watched links.
type Links struct {
	svc   *link.Service
	host  Host
	scope Scope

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

// List returns the links of the website the app works for.
func (l *Links) List() ([]link.Link, error) {
	site, err := siteID(l.host.Context(), l.scope)
	if err != nil {
		return nil, err
	}
	return l.svc.List(l.host.Context(), site)
}

// Add starts watching links for the website the app works for.
func (l *Links) Add(in []link.NewLink) (link.Added, error) {
	site, err := siteID(l.host.Context(), l.scope)
	if err != nil {
		return link.Added{}, err
	}
	return l.svc.Add(l.host.Context(), site, in)
}

// Delete stops watching a link.
func (l *Links) Delete(id string) error { return l.svc.Delete(l.host.Context(), id) }

// Check looks at one link now.
func (l *Links) Check(id string) (link.Link, error) { return l.svc.Check(l.host.Context(), id) }

// CheckAll looks at all links of the website the app works for and returns how many it checked.
func (l *Links) CheckAll() (int, error) {
	site, err := siteID(l.host.Context(), l.scope)
	if err != nil {
		return 0, err
	}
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
	return l.svc.CheckAll(ctx, site, func(done, total int) { l.host.Emit(ProgressEvent, Progress{Done: done, Total: total}) })
}

// StopChecking ends CheckAll. Links that are done keep their result.
func (l *Links) StopChecking() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.stop != nil {
		l.stop()
	}
}

// SEOAIO links the app with an account on the SEOAIO website. The app works only when signed
// in, for one website of the workspace. Signing in, sending reviewed links, having a reviewed
// post written and signing out are the only calls that change something there.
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

// Overview reads the workspace, its websites and credits. It only reads.
func (s *SEOAIO) Overview() (seoaio.Overview, error) {
	return s.svc.Overview(s.host.Context(), s.language())
}

// ChooseSite makes the app work for another website of the workspace. It reads only this computer.
func (s *SEOAIO) ChooseSite(siteID string) (seoaio.Site, error) {
	return s.svc.ChooseSite(s.host.Context(), siteID)
}

// Adopt gives what was kept before signing in was required to the websites of the workspace.
// It changes only this computer.
func (s *SEOAIO) Adopt() (adopt.Counts, error) { return s.svc.Adopt(s.host.Context()) }

// ReviewLinks shows which watched links would go to which website on SEOAIO.
func (s *SEOAIO) ReviewLinks() (seoaio.Review, error) {
	return s.svc.ReviewLinks(s.host.Context(), s.language())
}

// SendLinks adds the reviewed links to SEOAIO. It needs the token of an unchanged review.
func (s *SEOAIO) SendLinks(token string) (seoaio.Sent, error) {
	return s.svc.SendLinks(s.host.Context(), token, s.language())
}

// ReviewDraft asks SEOAIO the price of writing one post again for one place. SEOAIO reads the
// post to measure it; nothing is written or charged.
func (s *SEOAIO) ReviewDraft(directoryID, postID, instruction string) (seoaio.DraftReview, error) {
	return s.svc.ReviewDraft(s.host.Context(), s.language(), directoryID, postID, instruction)
}

// WriteDraft has SEOAIO write the reviewed post, which costs credits, and waits for it. It needs
// the token of an unchanged review.
func (s *SEOAIO) WriteDraft(token, directoryID, postID, instruction string) (seoaio.Draft, error) {
	return s.svc.WriteDraft(s.host.Context(), s.language(), token, directoryID, postID, instruction)
}

// WaitDraft waits again for a post that SEOAIO is still writing. It only reads.
func (s *SEOAIO) WaitDraft(directoryID, postID string) (seoaio.Draft, error) {
	return s.svc.WaitDraft(s.host.Context(), s.language(), directoryID, postID)
}

// Drafts lists the posts SEOAIO wrote for one place. It reads only this computer.
func (s *SEOAIO) Drafts(directoryID string) ([]seoaio.Draft, error) {
	return s.svc.Drafts(s.host.Context(), directoryID)
}

// EditDraft keeps the person's changes to a text for one place. It reads only this computer.
func (s *SEOAIO) EditDraft(directoryID, postID, title, body string) (seoaio.Draft, error) {
	return s.svc.EditDraft(s.host.Context(), directoryID, postID, title, body)
}

// OwnDraft takes the person's own post as the text for one place, without the AI. It reads
// only this computer.
func (s *SEOAIO) OwnDraft(directoryID, postID string) (seoaio.Draft, error) {
	return s.svc.OwnDraft(s.host.Context(), directoryID, postID)
}

// SignOut gives the key back to SEOAIO and forgets it here.
func (s *SEOAIO) SignOut() (seoaio.SignedOut, error) {
	return s.svc.SignOut(s.host.Context(), s.language())
}

// Publish posts reviewed texts to the places of the catalog that take posts through an API.
// Connecting an account and sending a reviewed post are the only calls that change something
// there, each when the person asks.
type Publish struct {
	svc  *publish.Service
	host Host
}

// Kinds lists the places that take posts through an API and how to connect to them.
func (p *Publish) Kinds() []publish.Spec { return p.svc.Kinds() }

// Place tells how a place takes posts and which account would post. It reads only this
// computer.
func (p *Publish) Place(directoryID string) (publish.Place, error) {
	return p.svc.Place(p.host.Context(), directoryID)
}

// Accounts lists the connected accounts. It reads only this computer.
func (p *Publish) Accounts() ([]publish.Account, error) { return p.svc.Accounts(p.host.Context()) }

// Ask opens the page of a forum where the person lets the app post. The forum then shows a
// text to paste into Connect.
func (p *Publish) Ask(directoryID string) error {
	address, err := p.svc.Ask(p.host.Context(), directoryID)
	if err != nil {
		return err
	}
	return openAddress(p.host, address)
}

// Connect checks what the person typed with the place and keeps the key in the keychain.
func (p *Publish) Connect(directoryID string, in publish.Credentials) (publish.Account, error) {
	return p.svc.Connect(p.host.Context(), directoryID, in)
}

// Disconnect forgets an account and its key.
func (p *Publish) Disconnect(id string) error { return p.svc.Disconnect(p.host.Context(), id) }

// Targets lists the categories, blogs or communities of a place. It only reads.
func (p *Publish) Targets(directoryID string) ([]publish.Target, error) {
	return p.svc.Targets(p.host.Context(), directoryID)
}

// Review shows exactly what would go where and hands out the token to send it. It reads only
// this computer.
func (p *Publish) Review(directoryID, postID, targetID string) (publish.Review, error) {
	return p.svc.Review(p.host.Context(), directoryID, postID, targetID)
}

// Send posts the reviewed text. It needs the token of an unchanged review.
func (p *Publish) Send(token, directoryID, postID, targetID string) (publish.Publication, error) {
	return p.svc.Send(p.host.Context(), token, directoryID, postID, targetID)
}

// Publications lists the posts at one place. It reads only this computer.
func (p *Publish) Publications(directoryID string) ([]publish.Publication, error) {
	return p.svc.Publications(p.host.Context(), directoryID)
}

// Assistants offers the AI tools of the person on this computer: Claude Code, Cursor and
// Antigravity. Each call starts the program of a tool, when the person opens or presses
// something that needs it. What a tool writes goes back to the person and nowhere else; the
// tool itself sends the material to its maker.
type Assistants struct {
	svc     *assistant.Service
	account *seoaio.Service
	host    Host
}

// List tells which tools are on this computer and who is signed in to them.
func (a *Assistants) List() (assistant.Overview, error) { return a.svc.List(a.host.Context()) }

// SignIn starts the sign-in of a tool, which opens the browser, and waits for it.
func (a *Assistants) SignIn(tool string) (assistant.Tool, error) {
	return a.svc.SignIn(a.host.Context(), tool)
}

// CancelSignIn stops waiting for the browser.
func (a *Assistants) CancelSignIn() { a.svc.CancelSignIn() }

// ChooseProfile makes Claude Code work with another of its accounts on this computer.
func (a *Assistants) ChooseProfile(tool, dir string) (assistant.Tool, error) {
	return a.svc.ChooseProfile(a.host.Context(), tool, dir)
}

// WritingEvent carries an assistant.Writing while a tool answers.
const WritingEvent = "assistant:writing"

// Message is one message of the person about the post in the editor.
type Message struct {
	Text string `json:"text"`
	// Selected is what the person has selected in the editor.
	Selected string           `json:"selected"`
	Earlier  []assistant.Turn `json:"earlier"`
	// Words is how long a new article should be; 0 leaves it to the kind of article.
	Words    int      `json:"words"`
	Title    string   `json:"title"`
	Body     string   `json:"body"`
	Link     string   `json:"link"`
	LinkText string   `json:"linkText"`
	Tags     []string `json:"tags"`
}

// Chat has a tool answer a message about a post and change the post. Nothing is saved or sent.
func (a *Assistants) Chat(tool string, m Message) (assistant.Answer, error) {
	return a.account.ToolChat(a.host.Context(), tool, assistant.Chat{
		Message: m.Text, Selected: m.Selected, Earlier: m.Earlier, Words: m.Words,
		Post: assistant.Post{Title: m.Title, Body: m.Body, Link: m.Link, LinkText: m.LinkText, Tags: m.Tags},
	}, func(w assistant.Writing) { a.host.Emit(WritingEvent, w) })
}

// WriteDraft has a tool write for one place and keeps the text on this computer.
func (a *Assistants) WriteDraft(tool, directoryID, postID, instruction string) (seoaio.Draft, error) {
	return a.account.ToolDraft(a.host.Context(), tool, directoryID, postID, instruction)
}

// Rules returns what the person wants in every text the tools write for the chosen website.
func (a *Assistants) Rules() (string, error) { return a.account.WritingRules(a.host.Context()) }

// SaveRules keeps the writing rules of the chosen website on this computer.
func (a *Assistants) SaveRules(rules string) error {
	return a.account.SaveWritingRules(a.host.Context(), rules)
}

// Stop ends what a tool is writing.
func (a *Assistants) Stop() { a.svc.Stop() }
