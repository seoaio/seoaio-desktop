// Package link watches links that the person placed on other websites.
package link

import (
	"context"
	"time"
)

// State of a link.
type State string

// Link states.
const (
	Waiting  State = "waiting" // not found yet
	Dofollow State = "dofollow"
	Nofollow State = "nofollow"
	Lost     State = "lost"
)

// Link is one watched link.
type Link struct {
	ID string `json:"id"`
	// SiteID is the website on SEOAIO that the link is for.
	SiteID string `json:"siteId"`
	Source string `json:"source"`
	Target string `json:"target"`
	Note   string `json:"note"`
	Anchor string `json:"anchor"`
	State  State  `json:"state" ts_type:"'waiting' | 'dofollow' | 'nofollow' | 'lost'"`
	// Misses counts the checks in a row in which the page was fine but the link was not there.
	Misses int `json:"misses"`
	// Problem is the message code of the last check if the page could not be read.
	Problem   string     `json:"problem"`
	CheckedAt *time.Time `json:"checkedAt" ts_type:"string | null"`
	LostAt    *time.Time `json:"lostAt" ts_type:"string | null"`
	CreatedAt time.Time  `json:"createdAt" ts_type:"string"`
}

// NewLink is one line of an import.
type NewLink struct {
	Source string `json:"source"`
	Target string `json:"target"`
	Note   string `json:"note"`
}

// Repository persists links.
type Repository interface {
	Add(ctx context.Context, links []Link) (int, error)
	List(ctx context.Context, siteID string) ([]Link, error)
	Get(ctx context.Context, id string) (Link, error)
	SaveCheck(ctx context.Context, l Link) error
	Delete(ctx context.Context, id string) error
}

// Reader downloads a page.
type Reader interface {
	Read(ctx context.Context, address string, localHosts []string) (Page, error)
}

// LocalSites lists the servers for which the person switched on local access.
type LocalSites interface {
	LocalHosts(ctx context.Context) ([]string, error)
}
