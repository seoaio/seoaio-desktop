// Package register opens a place where links are placed by hand in the browser of SEOAIO and
// fills in its sign-up or submission form for the website the app works for: the account of
// the website at that place, with a strong password kept in the keychain, and what the
// profile and the AI text for the place say. With an account there it fills in the sign-in form.
// The person checks the form, ticks what they agree to and sends it, or lets the app do both for
// the place they chose; a CAPTCHA is always theirs. The app notes the place as sent.
package register

import (
	"context"
	_ "embed"
	"encoding/json"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"golang.org/x/net/publicsuffix"
	"golang.org/x/text/unicode/norm"

	"seoaio/desktop/internal/browser"
	"seoaio/desktop/internal/directory"
	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/guard"
	"seoaio/desktop/internal/markup"
	"seoaio/desktop/internal/secret"
	"seoaio/desktop/internal/seoaio"
)

//go:embed fill.js
var fillScript string

const (
	world   = "seoaio-fill"
	binding = "seoaioTell"
	// logoField is how the script marks the field for the logo.
	logoField = "input[type=file][data-seoaio-logo]"
)

// Words are the lines of the panel the script shows in the page, in the language of the app.
// "{n}" stands for a number of fields.
type Words struct {
	Filled  string `json:"filled"`
	Missing string `json:"missing"`
	Check   string `json:"check"`
	Find    string `json:"find"`
	None    string `json:"none"`
	// Other says that the place signs people in with an account of another site only.
	Other string `json:"other"`
	// Of a form the app sends itself: the countdown and the way to stop it, what the person
	// has to do first, and what came of it.
	Sending string `json:"sending"`
	Stop    string `json:"stop"`
	Stopped string `json:"stopped"`
	Wait    string `json:"wait"`
	Captcha string `json:"captcha"`
	Hand    string `json:"hand"`
	Refused string `json:"refused"`
	Done    string `json:"done"`
}

// How says what to do with the form of a place.
type How struct {
	// SignIn looks for the sign-in form instead of the sign-up form.
	SignIn bool
	// Auto also agrees to the terms and sends the form, as the person set it for the app. A
	// CAPTCHA, a field without a value and anything to pay stay for the person.
	Auto bool
}

// Result says where the place opened and with which account.
type Result struct {
	Browser string            `json:"browser"`
	Account directory.Account `json:"account"`
	// Created is true when the app made the account just now.
	Created bool `json:"created"`
}

// Browser opens pages in the browser of SEOAIO.
type Browser interface {
	Open(ctx context.Context, page browser.Page) (browser.Program, error)
}

// Places are the places where links are placed by hand.
type Places interface {
	Find(ctx context.Context, id string) (directory.Directory, error)
}

// Accounts are the accounts of each website at the places.
type Accounts interface {
	Accounts(ctx context.Context, siteID, directoryID string) ([]directory.Account, error)
	SaveAccount(ctx context.Context, siteID string, in directory.AccountInput) (directory.Account, error)
	Password(ctx context.Context, siteID, id string) (secret.Text, error)
	JoinAccount(ctx context.Context, siteID, id string) error
}

// Profiles are what the person says about each website.
type Profiles interface {
	Profile(ctx context.Context, siteID string) (directory.Profile, error)
}

// Marks are how far each website is at each place.
type Marks interface {
	Mark(ctx context.Context, siteID, directoryID string) (directory.Mark, error)
	SaveMark(ctx context.Context, siteID, directoryID string, m directory.Mark) error
}

// Texts are the texts the AI of SEOAIO wrote for a place, the latest first.
type Texts interface {
	Drafts(ctx context.Context, directoryID string) ([]seoaio.Draft, error)
}

// Service holds the usecase.
type Service struct {
	Browser  Browser
	Places   Places
	Accounts Accounts
	Profiles Profiles
	Marks    Marks
	Texts    Texts
	Now      func() time.Time
	// Changed tells the interface that the mark of a place changed.
	Changed func(directoryID string)
}

// card is what the script fills in.
type card struct {
	Hosts       []string `json:"hosts"`
	Binding     string   `json:"binding"`
	SignIn      bool     `json:"signIn"`
	Auto        bool     `json:"auto"`
	Login       string   `json:"login"`
	Email       string   `json:"email"`
	Username    string   `json:"username"`
	Password    string   `json:"password"`
	Website     string   `json:"website"`
	Name        string   `json:"name"`
	Contact     string   `json:"contact"`
	Title       string   `json:"title"`
	Short       string   `json:"short"`
	Description string   `json:"description"`
	Phone       string   `json:"phone"`
	Address     string   `json:"address"`
	Category    string   `json:"category"`
	Logo        bool     `json:"logo"`
	Words       Words    `json:"words"`
}

// Open opens the place in a new tab and fills in its form. With accountID empty it takes the
// first account of the website there, or makes one: the email of the profile, a name from the
// website and a new strong password. How says which form it
// fills in, and whether it sends it. live lasts as long as the app; the tab is served in it.
func (s *Service) Open(ctx, live context.Context, site seoaio.Site, directoryID, accountID string, how How, words Words) (Result, error) {
	if site.ID == "" {
		return Result{}, fault.New("seoaio.no_site")
	}
	place, err := s.Places.Find(ctx, directoryID)
	if err != nil {
		return Result{}, err
	}
	start, err := guard.ParseURL(place.URL)
	if err != nil {
		return Result{}, fault.New("address.invalid").WithCause(err)
	}
	profile, err := s.Profiles.Profile(ctx, site.ID)
	if err != nil {
		return Result{}, err
	}
	account, created, err := s.account(ctx, site, place.ID, accountID, profile)
	if err != nil {
		return Result{}, err
	}
	password, err := s.Accounts.Password(ctx, site.ID, account.ID)
	if err != nil && fault.CodeOf(err) != "directory.no_password" {
		return Result{}, err
	}
	c := card{
		// An account made just now is not at the place yet: there is nothing to sign in to.
		SignIn: how.SignIn && !created, Auto: how.Auto, Login: first(account.Login, account.Email),
		Hosts: hosts(place), Binding: binding, Email: first(account.Email, profile.Email), Username: account.Login, Password: password.Reveal(),
		Website: first(site.URL, "https://"+site.Domain), Name: first(site.Name, site.Domain), Contact: profile.Contact, Title: first(site.Name, site.Domain),
		Short: profile.Short, Description: first(profile.Long, profile.Short), Phone: profile.Phone, Address: profile.Address,
		Category: profile.Category, Logo: picture(profile.LogoPath), Words: words,
	}
	if strings.Contains(c.Username, "@") {
		c.Username = username(site)
	}
	if t, ok := s.text(ctx, place.ID); ok {
		c.Title, c.Description = first(t.Title, c.Title), first(t.Body, c.Description)
	}
	script, err := json.Marshal(c) //nolint:gosec // G117: the password goes only into the form of its own place, in a world the page cannot read.
	if err != nil {
		return Result{}, err
	}
	program, err := s.Browser.Open(ctx, browser.Page{
		URL: start.String(), Script: strings.Replace(fillScript, "__CARD__", string(script), 1), World: world, Binding: binding,
		Told: s.told(live, site.ID, place.ID, account.ID, profile.LogoPath, c.Logo),
	})
	if err != nil {
		return Result{}, err
	}
	return Result{Browser: program.Name, Account: account, Created: created}, nil
}

// account is the account to sign up or in with.
func (s *Service) account(ctx context.Context, site seoaio.Site, placeID, accountID string, p directory.Profile) (directory.Account, bool, error) {
	list, err := s.Accounts.Accounts(ctx, site.ID, placeID)
	if err != nil {
		return directory.Account{}, false, err
	}
	if accountID != "" {
		i := slices.IndexFunc(list, func(a directory.Account) bool { return a.ID == accountID })
		if i < 0 {
			return directory.Account{}, false, fault.New("directory.account_not_found")
		}
		return list[i], false, nil
	}
	if len(list) > 0 {
		return list[0], false, nil
	}
	if strings.TrimSpace(p.Email) == "" {
		return directory.Account{}, false, fault.New("register.no_email")
	}
	password, err := directory.NewPassword()
	if err != nil {
		return directory.Account{}, false, err
	}
	a, err := s.Accounts.SaveAccount(ctx, site.ID, directory.AccountInput{DirectoryID: placeID, Login: username(site), Email: strings.TrimSpace(p.Email), Password: password, New: true})
	return a, err == nil, err
}

// text is the latest text the AI wrote for the place, as plain text.
func (s *Service) text(ctx context.Context, placeID string) (seoaio.Draft, bool) {
	list, err := s.Texts.Drafts(ctx, placeID)
	if err != nil {
		return seoaio.Draft{}, false
	}
	for _, d := range list {
		if d.State != seoaio.Written {
			continue
		}
		switch d.Format {
		case markup.HTMLText:
			d.Body = markup.Text(d.Body)
		case markup.Markdown:
			if body, err := markup.To(markup.Plain, d.Body); err == nil {
				d.Body = body
			}
		}
		return d, true
	}
	return seoaio.Draft{}, false
}

// told takes in what the script says: the person sent the form, or a field takes the logo.
func (s *Service) told(ctx context.Context, siteID, placeID, accountID, logo string, hasLogo bool) func(browser.Files, string) {
	return func(files browser.Files, payload string) {
		var m struct {
			Kind string `json:"kind"`
		}
		if json.Unmarshal([]byte(payload), &m) != nil {
			return
		}
		switch m.Kind {
		case "sent":
			// Best effort: without it the app only offers to sign up once more.
			_ = s.Accounts.JoinAccount(ctx, siteID, accountID)
			mark, err := s.Marks.Mark(ctx, siteID, placeID)
			if err != nil || mark.State != directory.ToDo && mark.State != "" {
				if s.Changed != nil {
					s.Changed(placeID)
				}
				return // the person noted more already
			}
			err = s.Marks.SaveMark(ctx, siteID, placeID, directory.Mark{State: directory.Sent, Day: s.Now().Local().Format(time.DateOnly)})
			if err == nil && s.Changed != nil {
				s.Changed(placeID)
			}
		case "logo":
			if hasLogo && files != nil {
				_ = files.SetFile(ctx, logoField, logo) // the person can still pick it there
			}
		}
	}
}

// hosts are the sites the script fills in: those of the start page and the main page of the
// place, each with its subdomains.
func hosts(d directory.Directory) []string {
	var out []string
	for _, raw := range []string{d.URL, d.Home} {
		u, err := guard.ParseURL(raw)
		if err != nil {
			continue
		}
		h := strings.ToLower(u.Hostname())
		if _, err := netip.ParseAddr(h); err != nil {
			if site, err := publicsuffix.EffectiveTLDPlusOne(h); err == nil {
				h = site
			}
		}
		if !slices.Contains(out, h) {
			out = append(out, h)
		}
	}
	return out
}

// picture reports whether the logo of the profile is a picture that is there.
func picture(path string) bool {
	if path == "" {
		return false
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg":
	default:
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// username is a name for the account: the letters and digits of the website's name, without
// accents, or of its domain.
func username(site seoaio.Site) string {
	for _, from := range []string{site.Name, strings.Split(site.Domain, ".")[0]} {
		var b strings.Builder
		for _, r := range norm.NFD.String(strings.ReplaceAll(strings.ReplaceAll(from, "đ", "d"), "Đ", "D")) {
			r = unicode.ToLower(r)
			if r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)) && b.Len() < 20 {
				b.WriteRune(r)
			}
		}
		if b.Len() >= 4 {
			return b.String()
		}
	}
	id := strings.ToLower(strings.ReplaceAll(site.ID, "-", ""))
	return "seoaio" + id[:min(6, len(id))]
}

func first(values ...string) string {
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" && v != "https://" {
			return v
		}
	}
	return ""
}
