package website

import (
	"context"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/guard"
	"seoaio/desktop/internal/secret"
	"seoaio/desktop/internal/store"
)

// Service holds the usecases.
type Service struct {
	Repo   Repository
	Vault  secret.Vault
	Tester Tester
}

func vaultKey(id string) string { return "wordpress:" + id }

// List returns all websites by name.
func (s *Service) List(ctx context.Context) ([]Website, error) { return s.Repo.List(ctx) }

// Get returns one website.
func (s *Service) Get(ctx context.Context, id string) (Website, error) { return s.Repo.Get(ctx, id) }

// Address completes and checks an address that a person typed.
func Address(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw != "" && !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := guard.ParseURL(raw)
	if err != nil {
		return nil, fault.New("address.invalid").WithCause(err)
	}
	u.Host = strings.ToLower(u.Host)
	return u, nil
}

// Save adds or changes a website. The password goes to the keychain and nowhere else.
func (s *Service) Save(ctx context.Context, in Input) (Website, error) {
	w := Website{ID: store.NewID(), CreatedAt: time.Now()}
	if in.ID != "" {
		old, err := s.Repo.Get(ctx, in.ID)
		if err != nil {
			return Website{}, err
		}
		w = old
	}
	u, err := Address(in.URL)
	if err != nil {
		return Website{}, err
	}
	u.RawQuery, u.Fragment = "", ""
	before := w
	w.URL, w.Kind, w.AllowLocal = strings.TrimRight(u.String(), "/"), in.Kind, in.AllowLocal
	if w.Name = strings.TrimSpace(in.Name); w.Name == "" {
		w.Name = u.Hostname()
	}
	password := secret.NewText(strings.TrimSpace(in.Password))
	switch in.Kind {
	case WordPress:
		w.PostURL, w.Username = "", strings.TrimSpace(in.Username)
		if u.Scheme != "https" && !in.AllowLocal {
			return Website{}, fault.New("website.needs_https") // the password would be readable on the way
		}
		if w.Username == "" {
			return Website{}, fault.New("website.needs_username")
		}
		// A stored password must not travel to another server or account by a mere edit.
		moved := before.URL != w.URL || before.Username != w.Username
		if password.Reveal() == "" && (moved || !before.PasswordSet) {
			return Website{}, fault.New("website.needs_password")
		}
	case Other:
		w.Username, password = "", secret.Text{}
		w.PostURL = ""
		if strings.TrimSpace(in.PostURL) != "" {
			p, err := Address(in.PostURL)
			if err != nil {
				return Website{}, err
			}
			w.PostURL = p.String()
		}
	default:
		return Website{}, fault.New("website.unknown_kind")
	}
	if password.Reveal() != "" {
		if err := s.Vault.Set(vaultKey(w.ID), password); err != nil {
			return Website{}, err
		}
		w.PasswordSet = true
	} else if w.Kind == Other && w.PasswordSet {
		if err := s.Vault.Delete(vaultKey(w.ID)); err != nil {
			return Website{}, err
		}
		w.PasswordSet = false
	}
	if err := s.Repo.Save(ctx, w); err != nil {
		if in.ID == "" && w.PasswordSet {
			_ = s.Vault.Delete(vaultKey(w.ID)) // nothing refers to it
		}
		return Website{}, err
	}
	return w, nil
}

const (
	maxShort = 500
	maxLong  = 10_000
)

// SaveProfile stores what directories ask for.
func (s *Service) SaveProfile(ctx context.Context, id string, p Profile) error {
	for _, f := range []*string{&p.Short, &p.Long, &p.Category, &p.Email, &p.Phone, &p.Address, &p.LogoPath} {
		*f = strings.TrimSpace(*f)
	}
	if utf8.RuneCountInString(p.Short) > maxShort {
		return fault.New("website.short_too_long", maxShort)
	}
	if utf8.RuneCountInString(p.Long) > maxLong {
		return fault.New("website.long_too_long", maxLong)
	}
	return s.Repo.SaveProfile(ctx, id, p)
}

// Delete forgets a website, its password, and everything that belongs to it.
func (s *Service) Delete(ctx context.Context, id string) error {
	w, err := s.Repo.Get(ctx, id)
	if err != nil {
		return err
	}
	if w.PasswordSet {
		if err := s.Vault.Delete(vaultKey(id)); err != nil {
			return err
		}
	}
	return s.Repo.Delete(ctx, id)
}

// Access returns what a client needs to reach a WordPress website.
func (s *Service) Access(ctx context.Context, id string) (Website, Access, error) {
	w, err := s.Repo.Get(ctx, id)
	if err != nil {
		return Website{}, Access{}, err
	}
	if w.Kind != WordPress {
		return Website{}, Access{}, fault.New("website.not_wordpress")
	}
	password, err := s.Vault.Get(vaultKey(id))
	if err != nil {
		return Website{}, Access{}, err
	}
	return w, Access{URL: w.URL, Username: w.Username, Password: password, Local: w.AllowLocal}, nil
}

// Test signs in once and reports who we are there. It only reads.
func (s *Service) Test(ctx context.Context, id string) (Account, error) {
	_, access, err := s.Access(ctx, id)
	if err != nil {
		return Account{}, err
	}
	return s.Tester.WhoAmI(ctx, access)
}

// LocalHosts lists the servers for which the person switched on local access.
func (s *Service) LocalHosts(ctx context.Context) ([]string, error) {
	all, err := s.Repo.List(ctx)
	if err != nil {
		return nil, err
	}
	var hosts []string
	for _, w := range all {
		if u, err := url.Parse(w.URL); err == nil && w.AllowLocal {
			hosts = append(hosts, guard.HostPort(u))
		}
	}
	return hosts, nil
}
