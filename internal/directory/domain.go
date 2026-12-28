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

// Kind of place: how a link gets there.
type Kind string

// Kinds.
const (
	KindDirectory Kind = "directory" // a list of websites, products or businesses
	KindLaunch    Kind = "launch"    // a place to launch a product on a given day
	KindBlog      Kind = "blog"      // a blog platform where anyone can write
	KindCommunity Kind = "community" // groups and networks
	KindForum     Kind = "forum"
	KindQA        Kind = "qa" // questions and answers
)

// Kinds lists every kind, in the order the interface shows them.
var Kinds = []Kind{KindDirectory, KindLaunch, KindBlog, KindCommunity, KindForum, KindQA}

// Format of the text a place takes.
type Format string

// Formats.
const (
	Plain    Format = "plain"
	Markdown Format = "markdown"
	HTML     Format = "html"
)

// FromCatalog marks the entries taken from the backlink-launchpad catalog of Wriai (MIT).
const FromCatalog = "backlink-launchpad"

// International is the country code of directories without a country.
const International = "INT"

// Directory is a place where a link to a website can be placed by hand: a directory, a launch
// platform, a blog platform, a community, a forum or a site of questions and answers.
type Directory struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	URL      string `json:"url"`  // the page where the person starts
	Home     string `json:"home"` // the main page of the place, when it is not the start page
	Kind     Kind   `json:"kind" ts_type:"'directory' | 'launch' | 'blog' | 'community' | 'forum' | 'qa'"`
	Category string `json:"category"`
	Country  string `json:"country"`  // ISO 3166 code or INT
	Language string `json:"language"` // ISO 639 code
	Price    Price  `json:"price" ts_type:"'free' | 'paid' | 'both' | 'unknown'"`
	// Format is what the editor of the place takes; MaxLength its limit in characters, 0 when
	// none is known.
	Format    Format `json:"format" ts_type:"'plain' | 'markdown' | 'html'"`
	MaxLength int    `json:"maxLength"`
	// Rules says in a sentence or two what the place allows: price, moderation, links. Mostly
	// in English, sometimes in Vietnamese, as the catalog has it.
	Rules  string   `json:"rules"`
	Topics []string `json:"topics"`
	// Priority is the score of the catalog, 0 to 100: fit, effort and value of the link.
	Priority int `json:"priority"`
	// Publisher names how the place can take a post through its API, empty when only by hand.
	Publisher string `json:"publisher"`
	// Unverified says that the catalog has not verified the start page or the rules yet.
	Unverified bool   `json:"unverified"`
	Note       string `json:"note"`
	Own        bool   `json:"own"` // added by the person
	// Source is FromCatalog for entries of the backlink-launchpad catalog, empty for those of
	// SEOAIO and of the person.
	Source string `json:"source"`
	// Checked is the day on which we last opened the address of a built-in entry ourselves.
	Checked string `json:"checked"`
	// Reached is the day on which an automatic check found the address of a catalog entry
	// answering on its own site. Nobody looked at the page, so it never stands for Checked.
	Reached string `json:"reached"`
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

// Mark is how far the person is with one website in one directory. Earlier versions also kept
// a note; it stays in the database, unused.
type Mark struct {
	State State  `json:"state" ts_type:"'to_do' | 'sent' | 'approved' | 'rejected'"`
	Day   string `json:"day"` // 2026-12-21, or empty
}

// Profile is what directories ask for, for one website on SEOAIO.
type Profile struct {
	Short    string `json:"short"`
	Long     string `json:"long"`
	Category string `json:"category"`
	Email    string `json:"email"`
	Phone    string `json:"phone"`
	Address  string `json:"address"`
	LogoPath string `json:"logoPath"`
	// Contact is the person the website names.
	Contact string `json:"contact"`
}

// Entry is a directory with the mark of the chosen website and how many accounts it has there.
type Entry struct {
	Directory
	Mark     Mark `json:"mark"`
	Accounts int  `json:"accounts"`
	// Joined is how many of the accounts are at the place already.
	Joined int `json:"joined"`
}

// Input is what the person fills in for a directory of their own.
type Input struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	URL      string `json:"url"`
	Kind     Kind   `json:"kind" ts_type:"'directory' | 'launch' | 'blog' | 'community' | 'forum' | 'qa' | ''"`
	Category string `json:"category"`
	Country  string `json:"country"`
	Language string `json:"language"`
	Price    Price  `json:"price" ts_type:"'free' | 'paid' | 'both' | 'unknown'"`
	Note     string `json:"note"`
}

// Repository persists the person's own directories, marks and accounts.
type Repository interface {
	Accounts
	List(ctx context.Context) ([]Directory, error)
	Get(ctx context.Context, id string) (Directory, error)
	Save(ctx context.Context, d Directory) error
	Delete(ctx context.Context, id string) error
	Marks(ctx context.Context, siteID string) (map[string]Mark, error)
	SaveMark(ctx context.Context, siteID, directoryID string, m Mark) error
	Profile(ctx context.Context, siteID string) (Profile, error)
	SaveProfile(ctx context.Context, siteID string, p Profile) error
}
