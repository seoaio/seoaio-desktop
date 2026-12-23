// Package talk helps to find conversations worth a reply and keeps drafts. It never loads a
// search engine or a forum itself: it builds addresses, the person's browser opens them.
package talk

import (
	"context"
	"time"
)

// State of a saved thread.
type State string

// States of a thread.
const (
	ToAnswer State = "to_answer"
	Answered State = "answered"
	Skipped  State = "skipped"
)

// Thread is a conversation somewhere on the web, with the reply the person is writing.
type Thread struct {
	ID string `json:"id"`
	// SiteID is the website on SEOAIO that the conversation matters for.
	SiteID    string    `json:"siteId"`
	URL       string    `json:"url"`
	Title     string    `json:"title"`
	Keyword   string    `json:"keyword"`
	State     State     `json:"state" ts_type:"'to_answer' | 'answered' | 'skipped'"`
	Reply     string    `json:"reply"`
	CreatedAt time.Time `json:"createdAt" ts_type:"string"`
	UpdatedAt time.Time `json:"updatedAt" ts_type:"string"`
}

// Query is what the person looks for.
type Query struct {
	Keyword  string `json:"keyword"`
	Language string `json:"language"`
	// Exact looks for the keyword as one phrase.
	Exact bool `json:"exact"`
	// Within limits the age: "", "week", "month" or "year".
	Within string `json:"within"`
	// Without is the person's own website, which need not show up.
	Without string `json:"without"`
}

// Search is one address to open in the browser. Name is a message key of the interface.
type Search struct {
	Name  string `json:"name"`
	Place string `json:"place"`
	Query string `json:"query"`
	URL   string `json:"url"`
}

// Repository persists threads.
type Repository interface {
	List(ctx context.Context, siteID string) ([]Thread, error)
	Get(ctx context.Context, id string) (Thread, error)
	Save(ctx context.Context, t Thread) error
	Delete(ctx context.Context, id string) error
}
