// Package directory lists places where websites can be entered by hand, and remembers how
// far the person is with each of them.
package directory

import "context"

// Price of an entry.
type Price string

// Prices.
const (
	Free Price = "free"
	Paid Price = "paid"
	Both Price = "both" // free entry, paid extras
	// Unknown means that the page we checked names no price.
	Unknown Price = "unknown"
)

// International is the country code of directories without a country.
const International = "INT"

// Directory is a place that lists websites or businesses.
type Directory struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	URL      string `json:"url"` // the page where the person starts
	Category string `json:"category"`
	Country  string `json:"country"`  // ISO 3166 code or INT
	Language string `json:"language"` // ISO 639 code
	Price    Price  `json:"price" ts_type:"'free' | 'paid' | 'both' | 'unknown'"`
	Note     string `json:"note"`
	Own      bool   `json:"own"` // added by the person
	// Checked is the day on which we last opened the address of a built-in entry.
	Checked string `json:"checked"`
}

// State of one website in one directory.
type State string

// States.
const (
	ToDo     State = "to_do"
	Sent     State = "sent"
	Approved State = "approved"
	Rejected State = "rejected"
)

// Mark is what the person noted about one website in one directory.
type Mark struct {
	State State  `json:"state" ts_type:"'to_do' | 'sent' | 'approved' | 'rejected'"`
	Day   string `json:"day"` // 2026-12-21, or empty
	Note  string `json:"note"`
}

// Entry is a directory with the mark of the chosen website.
type Entry struct {
	Directory
	Mark Mark `json:"mark"`
}

// Input is what the person fills in for a directory of their own.
type Input struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	URL      string `json:"url"`
	Category string `json:"category"`
	Country  string `json:"country"`
	Language string `json:"language"`
	Price    Price  `json:"price" ts_type:"'free' | 'paid' | 'both' | 'unknown'"`
	Note     string `json:"note"`
}

// Repository persists the person's own directories and marks.
type Repository interface {
	List(ctx context.Context) ([]Directory, error)
	Get(ctx context.Context, id string) (Directory, error)
	Save(ctx context.Context, d Directory) error
	Delete(ctx context.Context, id string) error
	Marks(ctx context.Context, websiteID string) (map[string]Mark, error)
	SaveMark(ctx context.Context, websiteID, directoryID string, m Mark) error
}
