// Package website keeps the person's own websites: how to post there and what directories
// want to know about them.
package website

import (
	"context"
	"time"

	"seoaio/desktop/internal/secret"
)

// Kind says how posts get to a website.
type Kind string

// Kinds of websites.
const (
	WordPress Kind = "wordpress" // through the REST API with an application password
	Other     Kind = "other"     // by hand in the browser
)

// Website is one of the person's own websites.
type Website struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	URL      string `json:"url"`
	Kind     Kind   `json:"kind" ts_type:"'wordpress' | 'other'"`
	Username string `json:"username"`
	// PasswordSet tells the interface that there is a password without asking the keychain.
	PasswordSet bool `json:"passwordSet"`
	// PostURL is the page where a new post is written by hand.
	PostURL string `json:"postUrl"`
	// AllowLocal is the person's explicit permission to reach this website although it is on
	// this computer or in the local network.
	AllowLocal bool      `json:"allowLocal"`
	Profile    Profile   `json:"profile"`
	CreatedAt  time.Time `json:"createdAt" ts_type:"string"`
}

// Profile is what directories ask for.
type Profile struct {
	Short    string `json:"short"`
	Long     string `json:"long"`
	Category string `json:"category"`
	Email    string `json:"email"`
	Phone    string `json:"phone"`
	Address  string `json:"address"`
	LogoPath string `json:"logoPath"`
}

// Input is what the person fills in. An empty password keeps the stored one.
type Input struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	URL        string `json:"url"`
	Kind       Kind   `json:"kind" ts_type:"'wordpress' | 'other'"`
	Username   string `json:"username"`
	Password   string `json:"password"`
	PostURL    string `json:"postUrl"`
	AllowLocal bool   `json:"allowLocal"`
}

// Repository persists websites.
type Repository interface {
	List(ctx context.Context) ([]Website, error)
	Get(ctx context.Context, id string) (Website, error)
	Save(ctx context.Context, w Website) error
	SaveProfile(ctx context.Context, id string, p Profile) error
	Delete(ctx context.Context, id string) error
}

// Tester signs in to a website without changing anything there.
type Tester interface {
	WhoAmI(ctx context.Context, a Access) (Account, error)
}

// Access is what a client needs to reach a WordPress website.
type Access struct {
	URL      string
	Username string
	Password secret.Text
	Local    bool
}

// Account is the user that a WordPress website knows us as.
type Account struct {
	Name       string `json:"name"`
	CanPublish bool   `json:"canPublish"`
}
