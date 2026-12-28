package directory

import (
	"context"
	"crypto/rand"
	"errors"
	"math/big"
	"net/mail"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/secret"
	"seoaio/desktop/internal/store"
)

// Account is an account the person made at a place, for one website on SEOAIO. The password
// is in the keychain and never leaves the app; PasswordSet tells whether there is one.
type Account struct {
	ID          string `json:"id"`
	DirectoryID string `json:"directoryId"`
	Login       string `json:"login"`
	Email       string `json:"email"`
	Note        string `json:"note"`
	PasswordSet bool   `json:"passwordSet"`
	// Joined is false while the app made the account but its sign-up form did not go out yet.
	Joined    bool      `json:"joined"`
	CreatedAt time.Time `json:"createdAt" ts_type:"string"`
	UpdatedAt time.Time `json:"updatedAt" ts_type:"string"`
}

// AccountInput is what the person fills in for an account. An empty password keeps the one
// stored before.
type AccountInput struct {
	ID          string `json:"id"`
	DirectoryID string `json:"directoryId"`
	Login       string `json:"login"`
	Email       string `json:"email"`
	Note        string `json:"note"`
	Password    string `json:"password"`
	// New is set by the app for an account that has yet to be made at the place.
	New bool `json:"-"`
}

// AccountCount is how many accounts a website has at a place, and how many of them are there
// already.
type AccountCount struct{ All, Joined int }

// Plans tells which plan the workspace is on.
type Plans interface {
	// Paid is true when the workspace was on a paid plan at the last visit to SEOAIO.
	Paid(ctx context.Context) (bool, error)
}

// Accounts persists the accounts at places.
type Accounts interface {
	Accounts(ctx context.Context, siteID, directoryID string) ([]Account, error)
	Account(ctx context.Context, siteID, id string) (Account, error)
	// AccountCounts counts the accounts of one website by place.
	AccountCounts(ctx context.Context, siteID string) (map[string]AccountCount, error)
	// AddAccount stores a new account unless the website has most of them at the place
	// already; then it returns errFull.
	AddAccount(ctx context.Context, siteID string, a Account, most int) error
	UpdateAccount(ctx context.Context, siteID string, a Account) error
	// JoinAccount notes that the account is at the place.
	JoinAccount(ctx context.Context, siteID, id string) error
	DeleteAccount(ctx context.Context, siteID, id string) error
	// AccountIDs lists the accounts at a place, of every website.
	AccountIDs(ctx context.Context, directoryID string) ([]string, error)
}

const (
	// FreeAccounts is how many accounts a website may keep at one place on a free plan.
	FreeAccounts = 1
	// PaidAccounts is how many it may keep on a paid plan.
	PaidAccounts = 50
	maxLogin     = 200
	maxEmail     = 254
	// maxPassword stays under what the keychain of Windows takes.
	maxPassword    = 256
	passwordLength = 20
)

var errFull = errors.New("the website has as many accounts at the place as it may")

func accountKey(id string) string { return "place-account:" + id }

// Accounts lists the accounts of one website at one place, the first made first.
func (s *Service) Accounts(ctx context.Context, siteID, directoryID string) ([]Account, error) {
	if siteID == "" {
		return nil, fault.New("seoaio.no_site")
	}
	return s.Repo.Accounts(ctx, siteID, directoryID)
}

// SaveAccount adds or changes an account of one website at a place. The password goes to the
// keychain and nowhere else. A free plan keeps one account at each place; a paid plan more.
func (s *Service) SaveAccount(ctx context.Context, siteID string, in AccountInput) (Account, error) {
	if siteID == "" {
		return Account{}, fault.New("seoaio.no_site")
	}
	now := time.Now().UTC().Truncate(time.Millisecond) // as it is stored
	a := Account{ID: store.NewID(), DirectoryID: in.DirectoryID, Joined: !in.New, CreatedAt: now}
	if in.ID != "" {
		old, err := s.Repo.Account(ctx, siteID, in.ID)
		if err != nil {
			return Account{}, err
		}
		a = old
	} else if err := s.known(ctx, in.DirectoryID); err != nil {
		return Account{}, err
	}
	a.Login, a.Email, a.Note, a.UpdatedAt = strings.TrimSpace(in.Login), strings.TrimSpace(in.Email), strings.TrimSpace(in.Note), now
	if err := checkAccount(a, in.Password); err != nil {
		return Account{}, err
	}
	if in.ID == "" {
		return s.addAccount(ctx, siteID, a, in.Password)
	}
	return s.updateAccount(ctx, siteID, a, in.Password)
}

// JoinAccount notes that the sign-up form of an account went out.
func (s *Service) JoinAccount(ctx context.Context, siteID, id string) error {
	return s.Repo.JoinAccount(ctx, siteID, id)
}

// updateAccount changes an account. When the change is refused, the password before it is put
// back in the keychain.
func (s *Service) updateAccount(ctx context.Context, siteID string, a Account, password string) (Account, error) {
	if password == "" {
		return a, s.Repo.UpdateAccount(ctx, siteID, a)
	}
	var before *secret.Text
	if a.PasswordSet {
		old, err := s.Vault.Get(accountKey(a.ID))
		if err != nil && fault.CodeOf(err) != "secret.missing" {
			return Account{}, err
		}
		if err == nil {
			before = &old
		}
	}
	if err := s.Vault.Set(accountKey(a.ID), secret.NewText(password)); err != nil {
		return Account{}, err
	}
	stored := a.PasswordSet
	a.PasswordSet = true
	err := s.Repo.UpdateAccount(ctx, siteID, a)
	switch {
	case err == nil:
		return a, nil
	case before != nil:
		_ = s.Vault.Set(accountKey(a.ID), *before)
	case !stored:
		_ = s.Vault.Delete(accountKey(a.ID)) // the row still says there is none
	}
	return Account{}, err
}

func (s *Service) addAccount(ctx context.Context, siteID string, a Account, password string) (Account, error) {
	paid, err := s.Plans.Paid(ctx)
	if err != nil {
		return Account{}, err
	}
	most := FreeAccounts
	if paid {
		most = PaidAccounts
	}
	if password != "" {
		if err := s.Vault.Set(accountKey(a.ID), secret.NewText(password)); err != nil {
			return Account{}, err
		}
		a.PasswordSet = true
	}
	err = s.Repo.AddAccount(ctx, siteID, a, most)
	switch {
	case err == nil:
		return a, nil
	case a.PasswordSet:
		_ = s.Vault.Delete(accountKey(a.ID)) // nothing refers to it
	}
	if errors.Is(err, errFull) {
		if paid {
			return Account{}, fault.New("directory.too_many_accounts", PaidAccounts)
		}
		return Account{}, fault.New("directory.accounts_need_paid_plan")
	}
	return Account{}, err
}

func checkAccount(a Account, password string) error {
	switch {
	case a.Login == "":
		return fault.New("directory.needs_login")
	case utf8.RuneCountInString(a.Login) > maxLogin:
		return fault.New("directory.login_too_long", maxLogin)
	case strings.ContainsFunc(a.Login, unicode.IsControl):
		return fault.New("directory.bad_login")
	case utf8.RuneCountInString(a.Note) > maxNote:
		return fault.New("directory.note_too_long", maxNote)
	case utf8.RuneCountInString(password) > maxPassword:
		return fault.New("directory.password_too_long", maxPassword)
	case strings.ContainsFunc(password, unicode.IsControl):
		return fault.New("directory.bad_password")
	}
	if a.Email == "" {
		return nil
	}
	parsed, err := mail.ParseAddress(a.Email)
	if err != nil || parsed.Address != a.Email || len(a.Email) > maxEmail {
		return fault.New("directory.bad_email")
	}
	return nil
}

// DeleteAccount forgets an account and its password.
func (s *Service) DeleteAccount(ctx context.Context, siteID, id string) error {
	if siteID == "" {
		return fault.New("seoaio.no_site")
	}
	a, err := s.Repo.Account(ctx, siteID, id)
	if err != nil {
		return err
	}
	if a.PasswordSet {
		if err := s.Vault.Delete(accountKey(id)); err != nil {
			return err
		}
	}
	return s.Repo.DeleteAccount(ctx, siteID, id)
}

// Password returns the password of an account, for the clipboard.
func (s *Service) Password(ctx context.Context, siteID, id string) (secret.Text, error) {
	if siteID == "" {
		return secret.Text{}, fault.New("seoaio.no_site")
	}
	a, err := s.Repo.Account(ctx, siteID, id)
	if err != nil {
		return secret.Text{}, err
	}
	if !a.PasswordSet {
		return secret.Text{}, fault.New("directory.no_password")
	}
	return s.Vault.Get(accountKey(id))
}

// Characters of new passwords, without those that look alike: 0 O o 1 l I.
const (
	lower   = "abcdefghijkmnpqrstuvwxyz"
	upper   = "ABCDEFGHJKLMNPQRSTUVWXYZ"
	digits  = "23456789"
	symbols = "!#%+-=?@_"
)

// NewPassword makes a password of 20 characters with small and capital letters, digits and
// symbols that most places accept.
func NewPassword() (string, error) {
	all := []rune(lower + upper + digits + symbols)
	for {
		out := make([]rune, passwordLength)
		for i := range out {
			n, err := rand.Int(rand.Reader, big.NewInt(int64(len(all))))
			if err != nil {
				return "", err
			}
			out[i] = all[n.Int64()]
		}
		p := string(out)
		if strings.ContainsAny(p, lower) && strings.ContainsAny(p, upper) && strings.ContainsAny(p, digits) && strings.ContainsAny(p, symbols) {
			return p, nil
		}
	}
}

// known checks that a place is in the catalog or among the person's own.
func (s *Service) known(ctx context.Context, directoryID string) error {
	list, err := Builtin()
	if err != nil {
		return err
	}
	if slices.ContainsFunc(list, func(d Directory) bool { return d.ID == directoryID }) {
		return nil
	}
	_, err = s.Repo.Get(ctx, directoryID)
	return err
}
