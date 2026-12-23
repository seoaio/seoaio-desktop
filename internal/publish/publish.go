// Package publish posts a text that the person reviewed to a place of the catalog that takes
// posts through an API: a forum, a blog or a page.
//
// The person connects an account once, for each kind of place and server; its key stays in
// the keychain. For each post the person sees exactly what goes where, and only then Send
// works, with the token of that review, once. Nothing is posted by itself.
package publish

import (
	"context"
	"crypto/rsa"
	"database/sql"
	"errors"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"seoaio/desktop/internal/confirm"
	"seoaio/desktop/internal/directory"
	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/markup"
	"seoaio/desktop/internal/post"
	"seoaio/desktop/internal/secret"
	"seoaio/desktop/internal/seoaio"
)

// Sign says how the app gets the right to post at a place.
type Sign string

// Ways to sign in.
const (
	ByKey         Sign = "key"          // a key that the person makes in the settings of the place
	ByPassword    Sign = "password"     // a name and a password, swapped once for a key; the password is not kept
	ByAppPassword Sign = "app_password" // a name and an app password, kept, to sign in for each post
	ByBrowser     Sign = "browser"      // the place asks the person in the browser and shows a text to paste
	ByCreate      Sign = "create"       // the app makes an account at the place under a name the person chooses
	ByApp         Sign = "app"          // the person's own app at the place and its token: four keys
	Nobody        Sign = "none"         // the place takes posts without an account
)

// Choice is what the person chooses at a place: where in it the post goes.
type Choice string

// Choices.
const (
	NoChoice  Choice = ""
	Category  Choice = "category"
	Blog      Choice = "blog"
	Community Choice = "community"
)

// Spec is what the app knows about a kind of place.
type Spec struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
	Sign Sign   `json:"sign" ts_type:"'key' | 'password' | 'app_password' | 'browser' | 'create' | 'app' | 'none'"`
	// API is the server of the API when all places of the kind share one; otherwise each place
	// is its own server.
	API string `json:"-"`
	// Help is the page where the person makes a key or an app password; {host} stands for the
	// server of the place.
	Help string `json:"help"`
	// Title says whether the place shows a title; MinTitle and MaxTitle are the shortest and
	// the longest it takes, 0 when it does not say.
	Title    bool `json:"title"`
	MinTitle int  `json:"minTitle"`
	MaxTitle int  `json:"maxTitle"`
	// Tags is the most tags the place takes, 0 when it takes none.
	Tags     int  `json:"tags"`
	NeedTags bool `json:"needTags"`
	// Choice is what the person chooses where the post goes; NeedChoice says it cannot be left.
	Choice     Choice `json:"choice" ts_type:"'' | 'category' | 'blog' | 'community'"`
	NeedChoice bool   `json:"needChoice"`
	// Limit is the most characters the place takes. It refuses longer posts. 0 when unknown.
	Limit int `json:"limit"`
	// Anonymous pages can be read by everyone with the address and belong to nobody.
	Anonymous bool `json:"anonymous"`
	// Expires says that pages are taken down after this many days; 0 when they stay.
	Expires int `json:"expires"`
	// tag turns a tag of the person into one that the place takes, or "".
	tag func(string) string
	// postReads says that even reading takes a POST, as with GraphQL.
	postReads bool
}

// Target is a category, blog or community that a post can go to.
type Target struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Slug is the short name in addresses, where the place has one.
	Slug string `json:"slug"`
}

// Account is the person at a place.
type Account struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	Host string `json:"host"`
	// Name is who the place knows the person as.
	Name string `json:"name"`
	// Client names this app at the place, where the place wants it with the key.
	Client    string    `json:"-"`
	Targets   []Target  `json:"targets"`
	CreatedAt time.Time `json:"createdAt" ts_type:"string"`
}

// Credentials are what the person types to connect an account. What is kept depends on the
// place: a key, an app password, or the key that the place gave for the password.
type Credentials struct {
	Username string `json:"username"`
	// Secret is the key, the password, the app password or the text the place showed.
	Secret string `json:"secret"`
	// AppKey and AppSecret name the person's own app at the place, with ByApp. Username and
	// Secret then hold the token of the app and its secret.
	AppKey    string `json:"appKey"`
	AppSecret string `json:"appSecret"`
}

// Identity is what a place says about an account when it is connected.
type Identity struct {
	Name    string
	Targets []Target
	// Key is what is kept in the keychain.
	Key secret.Text
}

// Submission is exactly what Send sends, and where. The person sees it field by field.
type Submission struct {
	Kind string `json:"kind"`
	// Endpoint is the server that receives the post.
	Endpoint  string   `json:"endpoint"`
	AccountID string   `json:"accountId"`
	Account   string   `json:"account"`
	Target    Target   `json:"target"`
	Title     string   `json:"title"`
	Body      string   `json:"body"`
	Format    string   `json:"format" ts_type:"'plain' | 'markdown' | 'html'"`
	Language  string   `json:"language"`
	Tags      []string `json:"tags"`
}

// Result is what the place answered.
type Result struct {
	URL string
	// Note is what the person needs later and gets only now, such as the code to change an
	// anonymous page.
	Note string
	// Expires is the day on which the place takes the page down, if it does.
	Expires string
	// Waiting says that the place holds the post until a moderator lets it through.
	Waiting bool
}

// State of a publication.
type State string

// States.
const (
	Unsure State = "unsure" // sent, but the place gave no clear answer
	Sent   State = "sent"
)

// Publication is a post at a place.
type Publication struct {
	SiteID      string `json:"siteId"`
	DirectoryID string `json:"directoryId"`
	PostID      string `json:"postId"`
	PostTitle   string `json:"postTitle"`
	State       State  `json:"state" ts_type:"'unsure' | 'sent'"`
	Account     string `json:"account"`
	Target      string `json:"target"`
	URL         string `json:"url"`
	Note        string `json:"note"`
	Expires     string `json:"expires"`
	// Waiting says that the place holds the post until a moderator lets it through.
	Waiting bool      `json:"waiting"`
	SentAt  time.Time `json:"sentAt" ts_type:"string"`
}

// Review is the confirmation the person sees before one post goes to one place.
type Review struct {
	Token      string     `json:"token"`
	Place      string     `json:"place"`
	Submission Submission `json:"submission"`
	Characters int        `json:"characters"`
	Limit      int        `json:"limit"`
	// Before is an earlier post of the same text at the same place.
	Before *Publication `json:"before"`
}

// Access is what a client needs to reach a place for an account.
type Access struct {
	Spec    Spec
	Base    string // the server of the API, such as https://example.org
	Account Account
	Key     secret.Text
}

// SignIn is what the person typed, for the place to check.
type SignIn struct {
	Username string
	Password secret.Text
	// The person's own app, with ByApp.
	AppKey    string
	AppSecret secret.Text
}

// ErrUnsure means that the place may or may not have taken the post.
var ErrUnsure = errors.New("outcome unknown")

// Remote reaches the places. SignIn and Send write, each when the person asks.
type Remote interface {
	SignIn(ctx context.Context, a Access, in SignIn) (Identity, error)
	Targets(ctx context.Context, a Access) ([]Target, error)
	Send(ctx context.Context, t confirm.Ticket, a Access, s Submission) (Result, error)
}

// Places are the catalog and the person's own directories.
type Places interface {
	Find(ctx context.Context, id string) (directory.Directory, error)
}

// Drafts are the texts written for one place.
type Drafts interface {
	Site(ctx context.Context) (seoaio.Site, error)
	Draft(ctx context.Context, directoryID, postID string) (seoaio.Draft, error)
}

// Posts are what the person wrote.
type Posts interface {
	Get(ctx context.Context, id string) (post.Post, error)
}

// Marks note how far the person is with a website in a directory.
type Marks interface {
	Mark(ctx context.Context, siteID, directoryID string) (directory.Mark, error)
	SaveMark(ctx context.Context, siteID, directoryID string, m directory.Mark) error
}

// Desk hands out confirmations.
type Desk interface {
	Issue(subject string, content any) (string, error)
	Redeem(token string, content any) (confirm.Ticket, error)
}

// Service holds the usecases.
type Service struct {
	DB     *sql.DB
	Vault  secret.Vault
	Remote Remote
	Desk   Desk
	Places Places
	Drafts Drafts
	Posts  Posts
	Marks  Marks
	Now    func() time.Time
	// Base is the server of the API for a place; tests point it to themselves.
	Base func(s Spec, place directory.Directory) string

	mu sync.Mutex
	// asks are key pairs that wait for the text that a place shows in the browser.
	asks map[string]ask
}

type ask struct {
	key     *rsa.PrivateKey
	nonce   string
	client  string
	expires time.Time
}

// A request in the browser is answered within this time or asked again.
const askLife = 30 * time.Minute

func vaultKey(id string) string { return "publish:" + id }

// Kinds lists the places that take posts through an API.
func (s *Service) Kinds() []Spec { return slices.Clone(specs) }

// where finds the kind and the server of a place.
func (s *Service) where(ctx context.Context, directoryID string) (directory.Directory, Spec, string, error) {
	place, err := s.Places.Find(ctx, directoryID)
	if err != nil {
		return directory.Directory{}, Spec{}, "", err
	}
	spec, ok := find(place.Publisher)
	if !ok {
		return directory.Directory{}, Spec{}, "", fault.New("publish.not_api")
	}
	base := s.base(spec, place)
	if base == "" {
		return directory.Directory{}, Spec{}, "", fault.New("publish.not_api")
	}
	return place, spec, base, nil
}

func (s *Service) base(spec Spec, place directory.Directory) string {
	if s.Base != nil {
		return s.Base(spec, place)
	}
	return Base(spec, place)
}

// Base is the server of the API of a place: the one of its kind, or its own.
func Base(spec Spec, place directory.Directory) string {
	if spec.API != "" {
		return spec.API
	}
	u, err := url.Parse(place.URL)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" {
		return ""
	}
	return "https://" + strings.ToLower(u.Host)
}

// host names the server of an account: the server of the API.
func host(base string) string {
	u, err := url.Parse(base)
	if err != nil {
		return base
	}
	return strings.ToLower(u.Host)
}

func find(kind string) (Spec, bool) {
	i := slices.IndexFunc(specs, func(s Spec) bool { return s.Kind == kind })
	if i < 0 {
		return Spec{}, false
	}
	return specs[i], true
}

// Place is what the interface shows about a place before anything is sent.
type Place struct {
	Spec Spec   `json:"spec"`
	Host string `json:"host"`
	// Help is the page where the person makes a key, on this server.
	Help string `json:"help"`
	// Account is the one that would post, if the person connected one.
	Account *Account `json:"account,omitempty"`
	// Target is the one that the address of the place names, such as ?category=showcase.
	Target string `json:"target"`
}

// Place tells how a place takes posts and which account would post. It reads only this
// computer.
func (s *Service) Place(ctx context.Context, directoryID string) (Place, error) {
	place, spec, base, err := s.where(ctx, directoryID)
	if err != nil {
		return Place{}, err
	}
	out := Place{Spec: spec, Host: host(base), Help: strings.ReplaceAll(spec.Help, "{host}", host(base))}
	if spec.Sign == Nobody {
		return out, nil
	}
	acc, err := s.account(ctx, "kind = ? AND host = ?", spec.Kind, out.Host)
	switch {
	case fault.CodeOf(err) == "publish.no_account":
		return out, nil
	case err != nil:
		return Place{}, err
	}
	out.Account = &acc
	if u, err := url.Parse(place.URL); err == nil {
		named := strings.ToLower(u.Query().Get("category"))
		for _, t := range acc.Targets {
			if named != "" && strings.ToLower(t.Slug) == named {
				out.Target = t.ID
			}
		}
	}
	return out, nil
}

// Accounts lists the connected accounts.
func (s *Service) Accounts(ctx context.Context) ([]Account, error) { return s.list(ctx) }

// Disconnect forgets an account and its key. The key itself stays valid at the place until the
// person withdraws it there.
func (s *Service) Disconnect(ctx context.Context, id string) error {
	if _, err := s.account(ctx, "id = ?", id); err != nil {
		return err
	}
	if err := s.Vault.Delete(vaultKey(id)); err != nil {
		return err
	}
	return s.remove(ctx, id)
}

// Connect checks what the person typed with the place and keeps the account; it takes the
// place of an earlier one for the same kind and server. Some places hand out a key for the
// password, Telegraph makes the account: this writes only when the person asks.
func (s *Service) Connect(ctx context.Context, directoryID string, in Credentials) (Account, error) {
	_, spec, base, err := s.where(ctx, directoryID)
	if err != nil {
		return Account{}, err
	}
	username, typed := strings.TrimSpace(in.Username), strings.TrimSpace(in.Secret)
	a := Access{Spec: spec, Base: base, Account: Account{Kind: spec.Kind, Host: host(base)}}
	sign := SignIn{Username: username, Password: secret.NewText(typed)}
	switch spec.Sign {
	case Nobody:
		return Account{}, fault.New("publish.no_account_needed")
	case ByBrowser:
		key, client, err := s.answer(host(base), typed)
		if err != nil {
			return Account{}, err
		}
		a.Key, a.Account.Client, sign.Password = key, client, secret.Text{}
	case ByKey:
		if typed == "" {
			return Account{}, fault.New("publish.needs_key")
		}
		a.Key, sign.Password = sign.Password, secret.Text{}
	case ByCreate:
		if username == "" {
			return Account{}, fault.New("publish.needs_name")
		}
	case ByPassword, ByAppPassword:
		if username == "" || typed == "" {
			return Account{}, fault.New("publish.needs_password")
		}
	case ByApp:
		sign.AppKey, sign.AppSecret = strings.TrimSpace(in.AppKey), secret.NewText(strings.TrimSpace(in.AppSecret))
		if username == "" || typed == "" || sign.AppKey == "" || sign.AppSecret.Reveal() == "" {
			return Account{}, fault.New("publish.needs_app")
		}
	}
	me, err := s.Remote.SignIn(ctx, a, sign)
	if err != nil {
		return Account{}, err
	}
	key := me.Key
	if key.Reveal() == "" {
		key = a.Key
	}
	if key.Reveal() == "" {
		return Account{}, fault.New("publish.bad_answer")
	}
	acc := Account{
		ID: storeID(), Kind: spec.Kind, Host: a.Account.Host, Name: clip(me.Name, 120), Client: a.Account.Client,
		Targets: tidyTargets(me.Targets), CreatedAt: s.Now().UTC(),
	}
	if acc.Name == "" {
		acc.Name = username
	}
	earlier, err := s.account(ctx, "kind = ? AND host = ?", acc.Kind, acc.Host)
	if err != nil && fault.CodeOf(err) != "publish.no_account" {
		return Account{}, err
	}
	if err := s.Vault.Set(vaultKey(acc.ID), key); err != nil {
		return Account{}, err
	}
	if err := s.keep(ctx, acc, earlier.ID); err != nil {
		_ = s.Vault.Delete(vaultKey(acc.ID)) // nothing refers to it
		return Account{}, err
	}
	if earlier.ID != "" {
		_ = s.Vault.Delete(vaultKey(earlier.ID)) // replaced; a key left behind harms nobody
	}
	return acc, nil
}

// Targets lists where at a place a post can go: the categories of a forum, the blogs of an
// account. It only reads, and keeps what the place said for Review and Send.
func (s *Service) Targets(ctx context.Context, directoryID string) ([]Target, error) {
	_, spec, base, err := s.where(ctx, directoryID)
	if err != nil || spec.Choice == NoChoice {
		return []Target{}, err
	}
	a, err := s.access(ctx, spec, base)
	if err != nil {
		return nil, err
	}
	list, err := s.Remote.Targets(ctx, a)
	if err != nil {
		return nil, err
	}
	list = tidyTargets(list)
	if err := s.saveTargets(ctx, a.Account.ID, list); err != nil {
		return nil, err
	}
	return list, nil
}

func (s *Service) access(ctx context.Context, spec Spec, base string) (Access, error) {
	a := Access{Spec: spec, Base: base}
	if spec.Sign == Nobody {
		return a, nil
	}
	acc, err := s.account(ctx, "kind = ? AND host = ?", spec.Kind, host(base))
	if err != nil {
		return Access{}, err
	}
	key, err := s.Vault.Get(vaultKey(acc.ID))
	if err != nil {
		return Access{}, err
	}
	a.Account, a.Key = acc, key
	return a, nil
}

type prepared struct {
	siteID     string
	place      directory.Directory
	access     Access
	submission Submission
	characters int
}

// prepare puts together what goes to the place: the text written for it, the account and
// what the person chose. Review and Send both do it, so an edit in between is noticed.
func (s *Service) prepare(ctx context.Context, directoryID, postID, targetID string) (prepared, error) {
	place, spec, base, err := s.where(ctx, directoryID)
	if err != nil {
		return prepared{}, err
	}
	site, err := s.Drafts.Site(ctx)
	if err != nil {
		return prepared{}, err
	}
	d, err := s.Drafts.Draft(ctx, directoryID, postID)
	if err != nil {
		return prepared{}, err
	}
	if d.State != seoaio.Written {
		return prepared{}, fault.New("publish.no_text")
	}
	p, err := s.Posts.Get(ctx, postID)
	if err != nil {
		return prepared{}, err
	}
	format := string(place.Format)
	body, err := fit(format, d.Format, d.Body)
	if err != nil {
		return prepared{}, err
	}
	title := strings.TrimSpace(d.Title)
	switch {
	case body == "":
		return prepared{}, fault.New("publish.no_text")
	case !spec.Title:
		title = ""
	case title == "":
		return prepared{}, fault.New("publish.needs_title")
	case utf8.RuneCountInString(title) < spec.MinTitle:
		return prepared{}, fault.New("publish.title_short", spec.MinTitle)
	case spec.MaxTitle > 0 && utf8.RuneCountInString(title) > spec.MaxTitle:
		return prepared{}, fault.New("publish.title_long", spec.MaxTitle)
	}
	n := markup.Count(format, body)
	if spec.Limit > 0 && n > spec.Limit {
		return prepared{}, fault.New("publish.too_long", n, spec.Limit)
	}
	tags := spec.tags(p.Tags)
	if spec.NeedTags && len(tags) == 0 {
		return prepared{}, fault.New("publish.needs_tags")
	}
	a, err := s.access(ctx, spec, base)
	if err != nil {
		return prepared{}, err
	}
	var target Target
	if spec.Choice != NoChoice {
		i := slices.IndexFunc(a.Account.Targets, func(t Target) bool { return t.ID == targetID })
		switch {
		case targetID == "" && spec.NeedChoice:
			return prepared{}, fault.New("publish.needs_target")
		case targetID != "" && i < 0:
			return prepared{}, fault.New("publish.unknown_target")
		case i >= 0:
			target = a.Account.Targets[i]
		}
	}
	return prepared{siteID: site.ID, place: place, access: a, characters: n, submission: Submission{
		Kind: spec.Kind, Endpoint: base, AccountID: a.Account.ID, Account: a.Account.Name, Target: target,
		Title: title, Body: body, Format: format, Language: place.Language, Tags: tags,
	}}, nil
}

// fit gives a text in the format of the place. A text written for the place has it already.
func fit(want, have, body string) (string, error) {
	body = strings.TrimSpace(body)
	switch {
	case want == have || want == markup.Markdown:
		return body, nil
	case have == markup.HTMLText:
		return markup.Text(body), nil // only a plain place wants something else than HTML
	}
	return markup.To(want, body)
}

func (spec Spec) tags(list []string) []string {
	out := []string{}
	for _, t := range list {
		if spec.tag != nil {
			t = spec.tag(t)
		}
		if t = strings.TrimSpace(t); t != "" && len(out) < spec.Tags && !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	return out
}

func subject(directoryID, postID string) string { return "publish/" + directoryID + "/" + postID }

// Review shows what would go to the place and hands out the token to send it. It reads only
// this computer.
func (s *Service) Review(ctx context.Context, directoryID, postID, targetID string) (Review, error) {
	p, err := s.prepare(ctx, directoryID, postID, targetID)
	if err != nil {
		return Review{}, err
	}
	token, err := s.Desk.Issue(subject(directoryID, postID), p.submission)
	if err != nil {
		return Review{}, err
	}
	r := Review{Token: token, Place: p.place.Name, Submission: p.submission, Characters: p.characters, Limit: p.access.Spec.Limit}
	if before, err := s.publication(ctx, p.siteID, directoryID, postID); err == nil {
		r.Before = &before
	} else if fault.CodeOf(err) != "publish.not_found" {
		return Review{}, err
	}
	return r, nil
}

// Send posts the reviewed text. The token must come from a Review of the same text, place,
// account and choice; everything is put together again and compared.
func (s *Service) Send(ctx context.Context, token, directoryID, postID, targetID string) (Publication, error) {
	if token == "" {
		return Publication{}, fault.New("confirm.missing")
	}
	p, err := s.prepare(ctx, directoryID, postID, targetID)
	if err != nil {
		return Publication{}, err
	}
	ticket, err := s.Desk.Redeem(token, p.submission)
	if err != nil {
		return Publication{}, err
	}
	before, err := s.publication(ctx, p.siteID, directoryID, postID)
	if err != nil && fault.CodeOf(err) != "publish.not_found" {
		return Publication{}, err
	}
	// Written down before sending: if the app dies halfway, the person still learns that there
	// may be a post.
	pub := Publication{
		SiteID: p.siteID, DirectoryID: directoryID, PostID: postID, State: Unsure,
		Account: p.submission.Account, Target: p.submission.Target.Name, SentAt: s.Now().UTC(),
	}
	if err := s.keepPublication(ctx, pub); err != nil {
		return Publication{}, err
	}
	result, err := s.Remote.Send(ctx, ticket, p.access, p.submission)
	// The outcome is stored even when the window was closed meanwhile.
	ctx = context.WithoutCancel(ctx)
	if err != nil {
		if errors.Is(err, ErrUnsure) {
			return Publication{}, err
		}
		return Publication{}, errors.Join(err, s.undo(ctx, pub, before))
	}
	pub.State, pub.URL, pub.Note, pub.Expires, pub.Waiting = Sent, result.URL, clip(result.Note, 500), clip(result.Expires, 40), result.Waiting
	if err := s.keepPublication(ctx, pub); err != nil {
		return Publication{}, err
	}
	return pub, s.mark(ctx, p.siteID, directoryID, pub)
}

// undo puts back what was there before a post that the place refused.
func (s *Service) undo(ctx context.Context, pub, before Publication) error {
	if before.SiteID != "" {
		return s.keepPublication(ctx, before)
	}
	return s.forget(ctx, pub)
}

// mark notes in the directory that the link was placed, unless the person noted more already.
func (s *Service) mark(ctx context.Context, siteID, directoryID string, pub Publication) error {
	m, err := s.Marks.Mark(ctx, siteID, directoryID)
	if err != nil || (m.State != "" && m.State != directory.ToDo) {
		return err
	}
	m.State, m.Day = directory.Sent, pub.SentAt.Local().Format(time.DateOnly)
	if m.Note == "" {
		m.Note = pub.URL
	}
	return s.Marks.SaveMark(ctx, siteID, directoryID, m)
}

// Publications lists the posts at one place, for the website the app works for.
func (s *Service) Publications(ctx context.Context, directoryID string) ([]Publication, error) {
	site, err := s.Drafts.Site(ctx)
	if err != nil {
		return nil, err
	}
	return s.publications(ctx, site.ID, directoryID)
}

func tidyTargets(list []Target) []Target {
	out := []Target{}
	for _, t := range list {
		t.ID, t.Name, t.Slug = strings.TrimSpace(t.ID), clip(t.Name, 120), clip(t.Slug, 120)
		if t.ID != "" && !slices.ContainsFunc(out, func(o Target) bool { return o.ID == t.ID }) && len(out) < 500 {
			if t.Name == "" {
				t.Name = t.ID
			}
			out = append(out, t)
		}
	}
	return out
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > n {
		return strings.TrimSpace(string(r[:n]))
	}
	return s
}
