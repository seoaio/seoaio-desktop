// Package wordpress talks to the REST API of the person's own WordPress websites.
//
// Everything here reads, except Send. Send is the only function of the whole app that
// changes something on another computer, and it demands a confirm.Ticket.
package wordpress

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"html"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"seoaio/desktop/internal/confirm"
	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/guard"
	"seoaio/desktop/internal/website"
)

const (
	timeout   = 30 * time.Second
	maxAnswer = 4 << 20
	maxTags   = 20
)

// Status of a post on the website.
type Status string

// Statuses that can be sent.
const (
	Draft   Status = "draft"
	Publish Status = "publish"
)

// Tag of a post. A new one is created on the website when the post is sent.
type Tag struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	New  bool   `json:"new"`
}

// Submission is exactly what Send sends, and where. The person confirms it field by field.
type Submission struct {
	PostURL  string `json:"postUrl"`
	TagURL   string `json:"tagUrl"`
	Username string `json:"username"`
	Title    string `json:"title"`
	HTML     string `json:"html"`
	Status   Status `json:"status" ts_type:"'draft' | 'publish'"`
	Tags     []Tag  `json:"tags"`
}

// Result of sending.
type Result struct {
	ID     int
	URL    string
	Status string
}

// ErrUnsure means that the website may or may not have received the post.
var ErrUnsure = errors.New("outcome unknown")

// Client reaches WordPress websites.
type Client struct{}

// The ?rest_route= form works with every permalink setting, /wp-json/ does not.
func route(base, path string, query ...string) string {
	q := url.Values{"rest_route": {path}}
	for i := 0; i+1 < len(query); i += 2 {
		q.Set(query[i], query[i+1])
	}
	return strings.TrimRight(base, "/") + "/?" + q.Encode()
}

// PostURL is the address that receives new posts of a website.
func PostURL(base string) string { return route(base, "/wp/v2/posts") }

// TagURL is the address that receives new tags of a website.
func TagURL(base string) string { return route(base, "/wp/v2/tags") }

func client(a website.Access, writes bool) (*http.Client, error) {
	u, err := guard.ParseURL(a.URL)
	if err != nil {
		return nil, fault.New("address.invalid").WithCause(err)
	}
	if u.Scheme != "https" && !a.Local {
		return nil, fault.New("website.needs_https")
	}
	o := guard.Options{Timeout: timeout, Writes: writes, StayPut: true}
	if a.Local {
		o.LocalHosts = []string{guard.HostPort(u)}
	}
	return guard.NewClient(o), nil
}

// WhoAmI signs in and reports the account.
func (Client) WhoAmI(ctx context.Context, a website.Access) (website.Account, error) {
	c, err := client(a, false)
	if err != nil {
		return website.Account{}, err
	}
	defer c.CloseIdleConnections()
	var me struct {
		Name         string          `json:"name"`
		Capabilities map[string]bool `json:"capabilities"`
	}
	if _, err := call(ctx, c, a, http.MethodGet, route(a.URL, "/wp/v2/users/me", "context", "edit"), nil, &me); err != nil {
		return website.Account{}, err
	}
	return website.Account{Name: me.Name, CanPublish: me.Capabilities["publish_posts"]}, nil
}

// FindTags looks up which tags exist already.
func (Client) FindTags(ctx context.Context, a website.Access, names []string) ([]Tag, error) {
	if len(names) > maxTags {
		return nil, fault.New("post.too_many_tags", maxTags)
	}
	c, err := client(a, false)
	if err != nil {
		return nil, err
	}
	defer c.CloseIdleConnections()
	out := make([]Tag, 0, len(names))
	for _, name := range names {
		var found []struct {
			ID   int    `json:"id"`
			Name string `json:"name"`
		}
		u := route(a.URL, "/wp/v2/tags", "search", name, "per_page", "100", "_fields", "id,name")
		if _, err := call(ctx, c, a, http.MethodGet, u, nil, &found); err != nil {
			return nil, err
		}
		tag := Tag{Name: name, New: true}
		for _, f := range found {
			if strings.EqualFold(html.UnescapeString(f.Name), name) {
				tag = Tag{ID: f.ID, Name: name}
				break
			}
		}
		out = append(out, tag)
	}
	return out, nil
}

// Send creates the tags that are new and then the post. It works only with a ticket for
// exactly this submission, and once per ticket.
func (Client) Send(ctx context.Context, ticket confirm.Ticket, a website.Access, s Submission) (Result, error) {
	if s.PostURL != PostURL(a.URL) || s.TagURL != TagURL(a.URL) || s.Username != a.Username {
		return Result{}, fault.New("confirm.changed") // the password belongs to another place
	}
	c, err := client(a, true)
	if err != nil {
		return Result{}, err
	}
	defer c.CloseIdleConnections()
	if err := ticket.Spend(s); err != nil {
		return Result{}, err
	}
	ids := make([]int, 0, len(s.Tags))
	for _, t := range s.Tags {
		if t.New {
			var made struct {
				ID int `json:"id"`
			}
			if _, err := call(ctx, c, a, http.MethodPost, s.TagURL, map[string]any{"name": t.Name}, &made); err != nil {
				return Result{}, err
			}
			t.ID = made.ID
		}
		ids = append(ids, t.ID)
	}
	var post struct {
		ID     int    `json:"id"`
		Link   string `json:"link"`
		Status string `json:"status"`
	}
	payload := map[string]any{"title": s.Title, "content": s.HTML, "status": s.Status}
	if len(ids) > 0 {
		payload["tags"] = ids
	}
	delivered, err := call(ctx, c, a, http.MethodPost, s.PostURL, payload, &post)
	if err != nil {
		if delivered {
			return Result{}, fault.New("wordpress.unsure").WithCause(errors.Join(ErrUnsure, err))
		}
		return Result{}, err
	}
	// The address is shown and opened later, so it must be a normal web address.
	if _, err := guard.ParseURL(post.Link); err != nil {
		post.Link = ""
	}
	return Result{ID: post.ID, URL: post.Link, Status: post.Status}, nil
}

// call does one request. maybeDone tells whether the website may have acted on it although
// there is an error.
func call(ctx context.Context, c *http.Client, a website.Access, method, address string, in, out any) (maybeDone bool, err error) {
	var body []byte
	if in != nil {
		if body, err = json.Marshal(in); err != nil {
			return false, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, address, bytes.NewReader(body))
	if err != nil {
		return false, err
	}
	req.SetBasicAuth(a.Username, a.Password.Reveal())
	req.Header.Set("Accept", "application/json")
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	// A repeated POST would create a second post; without GetBody it cannot be repeated.
	req.GetBody = nil
	resp, err := c.Do(req)
	if err != nil {
		var dial *net.OpError
		return !errors.As(err, &dial) || dial.Op != "dial", reachError(err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, readErr := guard.ReadLimited(resp.Body, maxAnswer)
	switch {
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		return false, fault.New("wordpress.moved", resp.Header.Get("Location"))
	case resp.StatusCode >= 500:
		return true, fault.New("wordpress.trouble", resp.StatusCode)
	case resp.StatusCode >= 400:
		return false, refusal(resp.StatusCode, raw)
	case readErr != nil:
		return true, fault.New("wordpress.bad_answer").WithCause(readErr)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return true, fault.New("wordpress.no_api").WithCause(err)
	}
	return true, nil
}

func reachError(err error) error {
	switch {
	case errors.Is(err, guard.ErrPrivate):
		return fault.New("address.private").WithCause(err)
	case errors.Is(err, guard.ErrNotLocal):
		return fault.New("address.not_local").WithCause(err)
	}
	return fault.New("wordpress.unreachable").WithCause(err)
}

// refusal explains a 4xx answer, with the website's own words if it gave any.
func refusal(status int, raw []byte) error {
	var answer struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	if json.Unmarshal(raw, &answer) != nil || answer.Code == "" {
		if status == http.StatusUnauthorized || status == http.StatusForbidden {
			return fault.New("wordpress.sign_in")
		}
		return fault.New("wordpress.no_api")
	}
	switch {
	case status == http.StatusUnauthorized || answer.Code == "incorrect_password" || answer.Code == "invalid_username":
		return fault.New("wordpress.sign_in")
	case answer.Code == "rest_no_route":
		return fault.New("wordpress.no_api")
	}
	text := []rune(html.UnescapeString(answer.Message))
	if len(text) > 300 {
		text = text[:300]
	}
	return fault.New("wordpress.refused", strconv.Itoa(status), string(text))
}
