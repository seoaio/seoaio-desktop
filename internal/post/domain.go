// Package post prepares one piece of content for several of the person's own websites.
package post

import (
	"context"
	"time"

	"seoaio/desktop/internal/confirm"
	"seoaio/desktop/internal/website"
	"seoaio/desktop/internal/wordpress"
)

// Post is the content that all versions share. The body is Markdown.
type Post struct {
	ID string `json:"id"`
	// SiteID is the website on SEOAIO that the post is for.
	SiteID    string    `json:"siteId"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	Link      string    `json:"link"`
	LinkText  string    `json:"linkText"`
	Tags      []string  `json:"tags"`
	Versions  []Version `json:"versions"`
	CreatedAt time.Time `json:"createdAt" ts_type:"string"`
	UpdatedAt time.Time `json:"updatedAt" ts_type:"string"`
}

// State of a version.
type State string

// States of a version.
const (
	Open   State = "open"   // not on the website yet
	Unsure State = "unsure" // sent, but the website gave no clear answer
	Sent   State = "sent"   // created through the REST API
	Placed State = "placed" // the person posted it by hand and said so
)

// Version is the post for one website.
type Version struct {
	WebsiteID string     `json:"websiteId"`
	Intro     string     `json:"intro"`
	State     State      `json:"state" ts_type:"'open' | 'unsure' | 'sent' | 'placed'"`
	RemoteURL string     `json:"remoteUrl"`
	SentAs    string     `json:"sentAs"`
	SentAt    *time.Time `json:"sentAt" ts_type:"string | null"`
}

// Input is what the person writes.
type Input struct {
	ID       string         `json:"id"`
	Title    string         `json:"title"`
	Body     string         `json:"body"`
	Link     string         `json:"link"`
	LinkText string         `json:"linkText"`
	Tags     []string       `json:"tags"`
	Versions []VersionInput `json:"versions"`
}

// VersionInput chooses a website and gives it an introduction of its own.
type VersionInput struct {
	WebsiteID string `json:"websiteId"`
	Intro     string `json:"intro"`
}

// Copy is a version ready for the clipboard.
type Copy struct {
	WebsiteID string `json:"websiteId"`
	Title     string `json:"title"`
	Text      string `json:"text"`
	HTML      string `json:"html"`
	Link      string `json:"link"`
	Tags      string `json:"tags"`
}

// Twin is a pair of versions that search engines will take for the same text.
type Twin struct {
	WebsiteA string `json:"websiteA"`
	WebsiteB string `json:"websiteB"`
	Percent  int    `json:"percent"`
}

// Prepared is a post as each website gets it.
type Prepared struct {
	Copies []Copy `json:"copies"`
	Twins  []Twin `json:"twins"`
}

// Review is the confirmation the person sees before one post goes to one website.
type Review struct {
	Token       string               `json:"token"`
	WebsiteName string               `json:"websiteName"`
	Account     string               `json:"account"`
	Submission  wordpress.Submission `json:"submission"`
	Before      Version              `json:"before"`
	Twins       []Twin               `json:"twins"`
}

// Repository persists posts and versions.
type Repository interface {
	List(ctx context.Context, siteID string) ([]Post, error)
	Get(ctx context.Context, id string) (Post, error)
	Save(ctx context.Context, p Post) error
	Delete(ctx context.Context, id string) error
	SaveOutcome(ctx context.Context, postID string, v Version) error
}

// Websites gives access to the person's websites.
type Websites interface {
	Get(ctx context.Context, id string) (website.Website, error)
	Access(ctx context.Context, id string) (website.Website, website.Access, error)
}

// Blog is a WordPress website. Send works only with a ticket from the confirm desk.
type Blog interface {
	WhoAmI(ctx context.Context, a website.Access) (website.Account, error)
	FindTags(ctx context.Context, a website.Access, names []string) ([]wordpress.Tag, error)
	Send(ctx context.Context, t confirm.Ticket, a website.Access, s wordpress.Submission) (wordpress.Result, error)
}

// Desk hands out confirmations.
type Desk interface {
	Issue(subject string, content any) (string, error)
	Redeem(token string, content any) (confirm.Ticket, error)
}
