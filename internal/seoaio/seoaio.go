// Package seoaio links the app with an account on the SEOAIO website. The app works only when
// signed in, for one workspace and one of its websites at a time, and shows the credits of the
// workspace. Links watched here can be added to the Backlink page there.
//
// The app signs in like a native app (RFC 8252): the person agrees in their own browser,
// which hands a one-time code to the app on 127.0.0.1, and the app trades the code and the
// PKCE verifier it kept to itself (RFC 7636) for a key of its own. The key lives in the
// keychain. Nothing goes to SEOAIO by itself: signing in, sending links after a review, having
// a post written for a place after seeing its price, and signing out are the only calls that
// change something there. Reading the workspace, its websites, credits and tasks changes
// nothing; asking the price of a post sends the post but changes nothing either.
package seoaio

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
	"unicode"

	"seoaio/desktop/internal/adopt"
	"seoaio/desktop/internal/confirm"
	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/guard"
	"seoaio/desktop/internal/link"
	"seoaio/desktop/internal/secret"
	"seoaio/desktop/internal/store"
)

// DefaultServer is offered when the person signs in for the first time. A release build
// sets it with -ldflags "-X seoaio/desktop/internal/seoaio.DefaultServer=https://...".
var DefaultServer = ""

const (
	// keyName is the entry of the key in the keychain.
	keyName = "seoaio:key"
	// waitForBrowser is how long the app listens for the browser to come back.
	waitForBrowser = 5 * time.Minute
	subject        = "seoaio/links"
	maxNote        = 300
	maxAddress     = 2000
)

// Account is the SEOAIO account of this app, without its key.
type Account struct {
	SignedIn      bool       `json:"signedIn"`
	Server        string     `json:"server"`
	AllowLocal    bool       `json:"allowLocal"`
	WorkspaceID   string     `json:"workspaceId"`
	WorkspaceName string     `json:"workspaceName"`
	Device        string     `json:"device"`
	SignedInAt    *time.Time `json:"signedInAt" ts_type:"string | null"`
}

// Server is where SEOAIO runs and how the app may reach it.
type Server struct {
	// URL is the scheme and host, without a path.
	URL string
	// Local allows a server on this computer or in the local network, also over plain http.
	Local bool
	// Language of the messages SEOAIO writes back.
	Language string
}

// Session is what SEOAIO answers to a code.
type Session struct {
	Key           secret.Text
	WorkspaceID   string
	WorkspaceName string
	Device        string
}

// Site is a website of the workspace on SEOAIO.
type Site struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Domain string `json:"domain"`
	URL    string `json:"url"`
}

// KeyInfo is what SEOAIO says about the key of this app.
type KeyInfo struct {
	WorkspaceID   string
	WorkspaceName string
	Credits       int64
	// Plan is empty when SEOAIO is older than the plan in its answer.
	Plan Plan
}

// Plan is the plan whose limits apply to the workspace, as SEOAIO said last. An empty code means
// that SEOAIO has not said yet; the app then counts it as free.
type Plan struct {
	Code string `json:"code"`
	Name string `json:"name"`
	// Paid opens what only paid plans have, such as more than one account at the same place.
	Paid bool `json:"paid"`
}

// Overview is the workspace as the app shows it.
type Overview struct {
	Account Account `json:"account"`
	Sites   []Site  `json:"sites"`
	// Site is the website the app works for, or nil while none is chosen.
	Site *Site `json:"site" ts_type:"Site | null"`
	// Credits of the workspace, or nil when SEOAIO could not be reached.
	Credits *int64 `json:"credits" ts_type:"number | null"`
	// Plan of the workspace; when SEOAIO could not be reached, as it was at the last visit.
	Plan Plan `json:"plan"`
	// Problem is the message code of why SEOAIO could not be reached. Sites are then those of
	// the last visit.
	Problem string `json:"problem"`
	// Earlier counts what was kept before signing in was required and belongs to no website.
	Earlier adopt.Counts `json:"earlier"`
}

// Line is one link as SEOAIO receives it.
type Line struct {
	Source string `json:"source"`
	Target string `json:"target"`
	Note   string `json:"note"`
}

// Group holds the links to one website on SEOAIO.
type Group struct {
	SiteID   string `json:"siteId"`
	SiteName string `json:"siteName"`
	Domain   string `json:"domain"`
	Links    []Line `json:"links"`
}

// Batch is exactly what SendLinks sends, and where. The person confirms it first.
type Batch struct {
	Server      string  `json:"server"`
	WorkspaceID string  `json:"workspaceId"`
	Groups      []Group `json:"groups"`
}

// Review is the batch with the token for exactly it.
type Review struct {
	Token     string `json:"token"`
	Workspace string `json:"workspace"`
	Batch     Batch  `json:"batch"`
	// Skipped counts the links to websites that are not on SEOAIO.
	Skipped int `json:"skipped"`
}

// Sent tells what SEOAIO did with a batch.
type Sent struct {
	Added int `json:"added"`
	// Known were there already.
	Known int `json:"known"`
}

// SignedOut tells whether SEOAIO also forgot the key, or only this computer did.
type SignedOut struct {
	Everywhere bool `json:"everywhere"`
}

// API is the SEOAIO website. Client is the real one.
type API interface {
	Exchange(ctx context.Context, s Server, code, verifier, redirect string) (Session, error)
	Key(ctx context.Context, s Server, key secret.Text) (KeyInfo, error)
	// Person is the email of the person who let the app sign in.
	Person(ctx context.Context, s Server, key secret.Text) (string, error)
	Sites(ctx context.Context, s Server, key secret.Text, workspaceID string) ([]Site, error)
	// AddLinks works only with a ticket for exactly this batch.
	AddLinks(ctx context.Context, ticket confirm.Ticket, s Server, key secret.Text, b Batch) (int, error)
	SignOut(ctx context.Context, s Server, key secret.Text) error
	// EstimateDraft asks the price of an order; it changes nothing on SEOAIO.
	EstimateDraft(ctx context.Context, s Server, key secret.Text, o Order) (Price, error)
	// WriteDraft works only with a ticket for exactly this order.
	WriteDraft(ctx context.Context, ticket confirm.Ticket, s Server, key secret.Text, o Order) (Job, error)
	// Job reads a task, waiting up to wait seconds for it to end.
	Job(ctx context.Context, s Server, key secret.Text, workspaceID, taskID string, wait int) (Job, error)
}

// Links are the links watched in this app.
type Links interface {
	List(ctx context.Context, siteID string) ([]link.Link, error)
}

// Earlier is what was kept before signing in was required.
type Earlier interface {
	Count(ctx context.Context) (adopt.Counts, error)
	Move(ctx context.Context, to string, sites []adopt.Site) (adopt.Counts, error)
}

// Desk hands out and takes back review tokens.
type Desk interface {
	Issue(subject string, content any) (string, error)
	Redeem(token string, content any) (confirm.Ticket, error)
}

// Service holds the usecases.
type Service struct {
	DB       *sql.DB
	Vault    secret.Vault
	API      API
	Links    Links
	Earlier  Earlier
	Places   Places
	Posts    Posts
	Profiles Profiles
	// Tools are the AI tools on this computer, which write without SEOAIO.
	Tools Tools
	Desk  Desk
	Now   func() time.Time
	// Device names this computer on SEOAIO.
	Device func() string

	mu      sync.Mutex
	waiting context.CancelFunc
}

// Status returns the account. It reads only this computer.
func (s *Service) Status(ctx context.Context) (Account, error) {
	a, err := s.stored(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return Account{Server: DefaultServer}, nil
	}
	if err != nil {
		return Account{}, err
	}
	if _, err := s.Vault.Get(keyName); err != nil {
		if fault.CodeOf(err) == "secret.missing" {
			return Account{Server: a.Server, AllowLocal: a.AllowLocal}, nil
		}
		return Account{}, err
	}
	a.SignedIn = true
	return a, nil
}

// SignIn opens SEOAIO in the browser, waits until the person agrees there and keeps the key.
func (s *Service) SignIn(ctx context.Context, address string, allowLocal bool, language string, browse func(string) error) (Account, error) {
	server, err := parseServer(address, allowLocal, language)
	if err != nil {
		return Account{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, waitForBrowser)
	defer cancel()
	if err := s.begin(cancel); err != nil {
		return Account{}, err
	}
	defer s.end()

	verifier, challenge := newPKCE()
	state := randomText()
	back, err := listen(ctx, state)
	if err != nil {
		return Account{}, err
	}
	defer back.close(ctx)
	device := s.Device()
	page := url.Values{"challenge": {challenge}, "state": {state}, "redirect": {back.redirect}, "device": {device}}
	if err := browse(server.page(language) + "?" + page.Encode()); err != nil {
		return Account{}, err
	}
	var got answer
	select {
	case got = <-back.answers:
	case <-ctx.Done():
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return Account{}, fault.New("seoaio.timeout")
		}
		return Account{}, fault.New("seoaio.cancelled")
	}
	if got.refused {
		return Account{}, fault.New("seoaio.denied")
	}
	session, err := s.API.Exchange(ctx, server, got.code, verifier, back.redirect)
	if err != nil {
		return Account{}, err
	}
	if err := s.Vault.Set(keyName, session.Key); err != nil {
		// The key is lost with this error; it shows on the website until removed there.
		return Account{}, err
	}
	now := s.Now()
	a := Account{SignedIn: true, Server: server.URL, AllowLocal: server.Local, WorkspaceID: session.WorkspaceID, WorkspaceName: session.WorkspaceName, Device: session.Device, SignedInAt: &now}
	// The website is chosen again: the workspace may be another one.
	err = store.WithinTx(ctx, s.DB, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "DELETE FROM seoaio_site"); err != nil {
			return err
		}
		// The plan of another workspace, and the email of another person, must not carry over: they
		// are read again with the websites.
		_, err := tx.ExecContext(ctx, `INSERT INTO seoaio_account (id, server, allow_local, workspace_id, workspace_name, device, signed_in_at, site_id) VALUES (1, ?, ?, ?, ?, ?, ?, '')
			ON CONFLICT (id) DO UPDATE SET server = excluded.server, allow_local = excluded.allow_local, workspace_id = excluded.workspace_id,
			workspace_name = excluded.workspace_name, device = excluded.device, signed_in_at = excluded.signed_in_at, site_id = '',
			plan_code = '', plan_name = '', plan_paid = 0, email = ''`,
			a.Server, a.AllowLocal, a.WorkspaceID, a.WorkspaceName, a.Device, now.UnixMilli())
		return err
	})
	if err != nil {
		return Account{}, fmt.Errorf("save account: %w", err)
	}
	return a, nil
}

// CancelSignIn stops waiting for the browser.
func (s *Service) CancelSignIn() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.waiting != nil {
		s.waiting()
	}
}

func (s *Service) begin(cancel context.CancelFunc) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.waiting != nil {
		return fault.New("seoaio.busy")
	}
	s.waiting = cancel
	return nil
}

func (s *Service) end() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.waiting = nil
}

// ReviewLinks shows which links would go to which website on SEOAIO, and hands out a token
// for exactly that. It reads the websites of the workspace from SEOAIO.
func (s *Service) ReviewLinks(ctx context.Context, language string) (Review, error) {
	a, server, key, err := s.current(ctx, language)
	if err != nil {
		return Review{}, err
	}
	site, err := s.Site(ctx)
	if err != nil {
		return Review{}, err
	}
	batch, skipped, err := s.batch(ctx, a, server, key, site.ID)
	if err != nil {
		return Review{}, err
	}
	token, err := s.Desk.Issue(subject, batch)
	return Review{Token: token, Workspace: a.WorkspaceName, Batch: batch, Skipped: skipped}, err
}

// SendLinks adds the reviewed links to the Backlink page on SEOAIO. Links that are there
// already are skipped by SEOAIO, so sending twice adds nothing.
func (s *Service) SendLinks(ctx context.Context, token, language string) (Sent, error) {
	a, server, key, err := s.current(ctx, language)
	if err != nil {
		return Sent{}, err
	}
	site, err := s.Site(ctx)
	if err != nil {
		return Sent{}, err
	}
	batch, _, err := s.batch(ctx, a, server, key, site.ID)
	if err != nil {
		return Sent{}, err
	}
	ticket, err := s.Desk.Redeem(token, batch)
	if err != nil {
		return Sent{}, err
	}
	added, err := s.API.AddLinks(ctx, ticket, server, key, batch)
	if err != nil {
		return Sent{}, s.signedOut(ctx, err)
	}
	total := 0
	for _, g := range batch.Groups {
		total += len(g.Links)
	}
	return Sent{Added: added, Known: total - added}, nil
}

// SignOut gives the key back to SEOAIO and forgets it here. When SEOAIO cannot be reached,
// the key is forgotten here anyway; the person can remove it on the website.
func (s *Service) SignOut(ctx context.Context, language string) (SignedOut, error) {
	_, server, key, err := s.current(ctx, language)
	if fault.CodeOf(err) == "seoaio.not_signed_in" {
		return SignedOut{Everywhere: true}, s.forget(ctx)
	}
	if err != nil {
		return SignedOut{}, err
	}
	err = s.API.SignOut(ctx, server, key)
	everywhere := err == nil || fault.CodeOf(err) == "seoaio.signed_out"
	return SignedOut{Everywhere: everywhere}, s.forget(ctx)
}

func (s *Service) batch(ctx context.Context, a Account, server Server, key secret.Text, siteID string) (Batch, int, error) {
	sites, err := s.API.Sites(ctx, server, key, a.WorkspaceID)
	if err != nil {
		return Batch{}, 0, s.signedOut(ctx, err)
	}
	links, err := s.Links.List(ctx, siteID)
	if err != nil {
		return Batch{}, 0, err
	}
	groups, skipped := match(links, sites)
	return Batch{Server: server.URL, WorkspaceID: a.WorkspaceID, Groups: groups}, skipped, nil
}

// signedOut forgets the key when SEOAIO no longer knows it.
func (s *Service) signedOut(ctx context.Context, err error) error {
	if fault.CodeOf(err) == "seoaio.signed_out" {
		return errors.Join(err, s.forget(ctx))
	}
	return err
}

func (s *Service) current(ctx context.Context, language string) (Account, Server, secret.Text, error) {
	a, err := s.stored(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return Account{}, Server{}, secret.Text{}, fault.New("seoaio.not_signed_in")
	}
	if err != nil {
		return Account{}, Server{}, secret.Text{}, err
	}
	key, err := s.Vault.Get(keyName)
	if fault.CodeOf(err) == "secret.missing" {
		return Account{}, Server{}, secret.Text{}, fault.New("seoaio.not_signed_in")
	}
	if err != nil {
		return Account{}, Server{}, secret.Text{}, err
	}
	return a, Server{URL: a.Server, Local: a.AllowLocal, Language: language}, key, nil
}

func (s *Service) stored(ctx context.Context) (Account, error) {
	var a Account
	var at sql.NullInt64
	err := s.DB.QueryRowContext(ctx, "SELECT server, allow_local, workspace_id, workspace_name, device, signed_in_at FROM seoaio_account WHERE id = 1").
		Scan(&a.Server, &a.AllowLocal, &a.WorkspaceID, &a.WorkspaceName, &a.Device, &at)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Account{}, err
		}
		return Account{}, fmt.Errorf("read account: %w", err)
	}
	a.SignedInAt = store.Time(at)
	return a, nil
}

// forget removes the key, the workspace and its websites; the address of the server stays for
// next time. The data of the websites stays on this computer.
func (s *Service) forget(ctx context.Context) error {
	if err := s.Vault.Delete(keyName); err != nil {
		return err
	}
	err := store.WithinTx(ctx, s.DB, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "UPDATE seoaio_account SET workspace_id = '', workspace_name = '', device = '', site_id = '', plan_code = '', plan_name = '', plan_paid = 0, email = ''"); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "DELETE FROM seoaio_site")
		return err
	})
	if err != nil {
		return fmt.Errorf("forget account: %w", err)
	}
	return nil
}

// parseServer accepts the address of SEOAIO, which must use https unless it is local.
func parseServer(raw string, local bool, language string) (Server, error) {
	u, err := guard.ParseURL(raw)
	if err != nil {
		return Server{}, fault.New("address.invalid").WithCause(err)
	}
	if u.Scheme != "https" && !local {
		return Server{}, fault.New("seoaio.needs_https")
	}
	return Server{URL: u.Scheme + "://" + strings.ToLower(u.Host), Local: local, Language: language}, nil
}

// page is the address of the page where the person agrees, in their language.
func (s Server) page(language string) string {
	if language == "en" {
		return s.URL + "/en/app/desktop"
	}
	return s.URL + "/app/desktop"
}

// match puts each link with the SEOAIO website it points to. Links to other websites, and
// links from a website to itself, stay here.
func match(links []link.Link, sites []Site) ([]Group, int) {
	groups := make([]Group, 0, len(sites))
	index := map[string]int{}
	for _, site := range sites {
		index[bare(site.Domain)] = len(groups)
		groups = append(groups, Group{SiteID: site.ID, SiteName: site.Name, Domain: site.Domain, Links: []Line{}})
	}
	skipped := 0
	for _, l := range links {
		i, ok := index[hostOf(l.Target)]
		if !ok || hostOf(l.Source) == bare(groups[i].Domain) || len(l.Source) > maxAddress || len(l.Target) > maxAddress {
			skipped++
			continue
		}
		groups[i].Links = append(groups[i].Links, Line{Source: l.Source, Target: l.Target, Note: clip(l.Note, maxNote)})
	}
	out := groups[:0]
	for _, g := range groups {
		if len(g.Links) > 0 {
			out = append(out, g)
		}
	}
	return out, skipped
}

func hostOf(address string) string {
	u, err := guard.ParseURL(address)
	if err != nil {
		return ""
	}
	return bare(u.Hostname())
}

func bare(host string) string { return strings.TrimPrefix(strings.ToLower(host), "www.") }

func clip(text string, limit int) string {
	r := []rune(strings.TrimSpace(text))
	if len(r) > limit {
		r = r[:limit]
	}
	return string(r)
}

// DeviceName is the name of this computer as the person knows it.
func DeviceName() string {
	name, err := os.Hostname()
	if err != nil {
		return "SEOAIO Desktop"
	}
	name = strings.TrimSuffix(name, ".local")
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, name)
	name = clip(strings.Join(strings.Fields(name), " "), 80)
	if name == "" {
		return "SEOAIO Desktop"
	}
	return name
}
