package directory

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/secret"
	"seoaio/desktop/internal/store"
	"seoaio/desktop/internal/website"
)

// Categories that directories are sorted into.
var Categories = []string{"startup", "software", "ai", "tech", "marketing", "open_source", "local", "b2b", "registry", "reviews", "design", "blog", "general", "classifieds", "industry"}

// Service holds the usecases.
type Service struct {
	Repo Repository
	// Vault keeps the passwords of the accounts at places.
	Vault secret.Vault
	Plans Plans
	// Person gives a profile without an email of its own the email of the person signed in to
	// SEOAIO. Without it, such a profile has no email.
	Person Person
}

// Person is who signed the app in to SEOAIO.
type Person interface {
	// Email is the email of the person as SEOAIO said last, or "" when it never said.
	Email(ctx context.Context) (string, error)
}

const maxNote = 2000

// List returns all directories with the marks of one website on SEOAIO and how many accounts it
// has there. Without a website all marks are "to do".
func (s *Service) List(ctx context.Context, siteID string) ([]Entry, error) {
	list, err := Builtin()
	if err != nil {
		return nil, err
	}
	own, err := s.Repo.List(ctx)
	if err != nil {
		return nil, err
	}
	marks, accounts := map[string]Mark{}, map[string]AccountCount{}
	if siteID != "" {
		if marks, err = s.Repo.Marks(ctx, siteID); err != nil {
			return nil, err
		}
		if accounts, err = s.Repo.AccountCounts(ctx, siteID); err != nil {
			return nil, err
		}
	}
	out := make([]Entry, 0, len(own)+len(list))
	for _, d := range slices.Concat(own, list) {
		if d.Topics == nil {
			d.Topics = []string{} // a list for the interface, never null
		}
		m, ok := marks[d.ID]
		if !ok {
			m = Mark{State: ToDo}
		}
		out = append(out, Entry{Directory: d, Mark: m, Accounts: accounts[d.ID].All, Joined: accounts[d.ID].Joined})
	}
	return out, nil
}

// Find returns one directory, of the app or of the person.
func (s *Service) Find(ctx context.Context, id string) (Directory, error) {
	list, err := Builtin()
	if err != nil {
		return Directory{}, err
	}
	for _, d := range list {
		if d.ID == id {
			return d, nil
		}
	}
	return s.Repo.Get(ctx, id)
}

var (
	country  = regexp.MustCompile(`^([A-Z]{2}|INT)$`)
	langCode = regexp.MustCompile(`^[a-z]{2}$`)
)

func check(in Input) (Directory, error) {
	d := Directory{ID: in.ID, Name: strings.TrimSpace(in.Name), Kind: in.Kind, Category: strings.TrimSpace(in.Category), Country: strings.ToUpper(strings.TrimSpace(in.Country)),
		Language: strings.ToLower(strings.TrimSpace(in.Language)), Price: in.Price, Format: Plain, Note: strings.TrimSpace(in.Note), Own: true}
	u, err := website.Address(in.URL)
	if err != nil {
		return Directory{}, err
	}
	d.URL = u.String()
	if d.Name == "" {
		d.Name = u.Hostname()
	}
	if d.Kind == "" {
		d.Kind = KindDirectory
	}
	if d.Category == "" {
		d.Category = "general"
	}
	if d.Country == "" {
		d.Country = International
	}
	if d.Language == "" {
		d.Language = "en"
	}
	if d.Price == "" {
		d.Price = Unknown
	}
	switch {
	case !slices.Contains(Kinds, d.Kind):
		return Directory{}, fault.New("directory.unknown_kind", string(d.Kind))
	case !slices.Contains(Categories, d.Category):
		return Directory{}, fault.New("directory.unknown_category", d.Category)
	case !country.MatchString(d.Country):
		return Directory{}, fault.New("directory.unknown_country", d.Country)
	case !langCode.MatchString(d.Language):
		return Directory{}, fault.New("directory.unknown_language", d.Language)
	case !slices.Contains([]Price{Free, Paid, Both, Unknown}, d.Price):
		return Directory{}, fault.New("directory.unknown_price", string(d.Price))
	case utf8.RuneCountInString(d.Note) > maxNote:
		return Directory{}, fault.New("directory.note_too_long", maxNote)
	}
	return d, nil
}

// Save adds or changes a directory of the person's own.
func (s *Service) Save(ctx context.Context, in Input) (Directory, error) {
	d, err := check(in)
	if err != nil {
		return Directory{}, err
	}
	if d.ID == "" {
		d.ID = store.NewID()
	} else if _, err := s.Repo.Get(ctx, d.ID); err != nil {
		return Directory{}, err // built-in entries are not in the repository and stay as they are
	}
	return d, s.Repo.Save(ctx, d)
}

// Delete removes a directory of the person's own with all its marks and accounts, of every
// website, and the passwords of the accounts.
func (s *Service) Delete(ctx context.Context, id string) error {
	if _, err := s.Repo.Get(ctx, id); err != nil {
		return err
	}
	ids, err := s.Repo.AccountIDs(ctx, id)
	if err != nil {
		return err
	}
	for _, account := range ids {
		if err := s.Vault.Delete(accountKey(account)); err != nil {
			return err
		}
	}
	return s.Repo.Delete(ctx, id)
}

// Mark returns what the person noted about one website in one directory.
func (s *Service) Mark(ctx context.Context, siteID, directoryID string) (Mark, error) {
	marks, err := s.Repo.Marks(ctx, siteID)
	if err != nil {
		return Mark{}, err
	}
	if m, ok := marks[directoryID]; ok {
		return m, nil
	}
	return Mark{State: ToDo}, nil
}

// SaveMark notes how far the person is with one website on SEOAIO in one directory.
func (s *Service) SaveMark(ctx context.Context, siteID, directoryID string, m Mark) error {
	if siteID == "" {
		return fault.New("seoaio.no_site")
	}
	switch m.State {
	case ToDo, Sent, Approved, Rejected:
	default:
		return fault.New("directory.unknown_state")
	}
	if m.Day != "" {
		if _, err := time.Parse(time.DateOnly, m.Day); err != nil {
			return fault.New("directory.bad_day").WithCause(err)
		}
	}
	if err := s.known(ctx, directoryID); err != nil {
		return err
	}
	return s.Repo.SaveMark(ctx, siteID, directoryID, m)
}

const (
	maxShort = 500
	maxLong  = 10_000
)

// Profile returns what directories ask for, for one website on SEOAIO. Without an email of its
// own it has the email of the person signed in to SEOAIO.
func (s *Service) Profile(ctx context.Context, siteID string) (Profile, error) {
	p, err := s.Repo.Profile(ctx, siteID)
	if err != nil || p.Email != "" || s.Person == nil {
		return p, err
	}
	p.Email, err = s.Person.Email(ctx)
	return p, err
}

// SaveProfile stores what directories ask for, for one website on SEOAIO.
func (s *Service) SaveProfile(ctx context.Context, siteID string, p Profile) error {
	if siteID == "" {
		return fault.New("seoaio.no_site")
	}
	for _, f := range []*string{&p.Short, &p.Long, &p.Category, &p.Email, &p.Phone, &p.Address, &p.LogoPath, &p.Contact} {
		*f = strings.TrimSpace(*f)
	}
	if utf8.RuneCountInString(p.Short) > maxShort {
		return fault.New("profile.short_too_long", maxShort)
	}
	if utf8.RuneCountInString(p.Long) > maxLong {
		return fault.New("profile.long_too_long", maxLong)
	}
	return s.Repo.SaveProfile(ctx, siteID, p)
}
