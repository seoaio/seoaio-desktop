package seoaio

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/mail"
	"net/url"
	"strconv"
	"strings"
	"time"

	"seoaio/desktop/internal/confirm"
	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/guard"
	"seoaio/desktop/internal/secret"
)

const (
	timeout   = 30 * time.Second
	maxAnswer = 4 << 20
	// maxEmail is the longest address that mail servers take (RFC 5321).
	maxEmail = 254
	// chunk is the most links SEOAIO takes in one request.
	chunk = 200
)

// Client reaches the SEOAIO website.
type Client struct{}

func client(s Server, writes bool) (*http.Client, error) {
	u, err := guard.ParseURL(s.URL)
	if err != nil {
		return nil, fault.New("address.invalid").WithCause(err)
	}
	if u.Scheme != "https" && !s.Local {
		return nil, fault.New("seoaio.needs_https")
	}
	o := guard.Options{Timeout: timeout, Writes: writes, StayPut: true}
	if s.Local {
		o.LocalHosts = []string{guard.HostPort(u)}
	}
	return guard.NewClient(o), nil
}

// Exchange trades the code from the browser for a key.
func (Client) Exchange(ctx context.Context, s Server, code, verifier, redirect string) (Session, error) {
	c, err := client(s, true)
	if err != nil {
		return Session{}, err
	}
	defer c.CloseIdleConnections()
	var got struct {
		Key           string `json:"key"`
		WorkspaceID   string `json:"workspaceId"`
		WorkspaceName string `json:"workspaceName"`
		Device        string `json:"device"`
	}
	body := map[string]string{"code": code, "verifier": verifier, "redirectUri": redirect}
	if err := call(ctx, c, s, http.MethodPost, "/auth/desktop/token", secret.Text{}, body, &got); err != nil {
		return Session{}, err
	}
	if got.Key == "" || got.WorkspaceID == "" {
		return Session{}, fault.New("seoaio.bad_answer")
	}
	return Session{Key: secret.NewText(got.Key), WorkspaceID: got.WorkspaceID, WorkspaceName: got.WorkspaceName, Device: got.Device}, nil
}

// Key reads the workspace of the key, its credits and its plan. It only reads.
func (Client) Key(ctx context.Context, s Server, key secret.Text) (KeyInfo, error) {
	c, err := client(s, false)
	if err != nil {
		return KeyInfo{}, err
	}
	defer c.CloseIdleConnections()
	var got struct {
		WorkspaceID   string `json:"workspaceId"`
		WorkspaceName string `json:"workspaceName"`
		Credits       *int64 `json:"credits"`
		// Plan is missing in the answer of an older SEOAIO.
		Plan *struct {
			Code         string `json:"code"`
			Name         string `json:"name"`
			PaidFeatures bool   `json:"paidFeatures"`
		} `json:"plan"`
	}
	if err := call(ctx, c, s, http.MethodGet, "/key", key, nil, &got); err != nil {
		return KeyInfo{}, err
	}
	if got.WorkspaceID == "" || got.Credits == nil {
		return KeyInfo{}, fault.New("seoaio.bad_answer")
	}
	info := KeyInfo{WorkspaceID: got.WorkspaceID, WorkspaceName: got.WorkspaceName, Credits: *got.Credits}
	if got.Plan != nil {
		info.Plan = Plan{Code: got.Plan.Code, Name: got.Plan.Name, Paid: got.Plan.PaidFeatures}
	}
	return info, nil
}

// Person reads the email of the person who let this app sign in. It only reads.
func (Client) Person(ctx context.Context, s Server, key secret.Text) (string, error) {
	c, err := client(s, false)
	if err != nil {
		return "", err
	}
	defer c.CloseIdleConnections()
	var got struct {
		Email string `json:"email"`
	}
	if err := call(ctx, c, s, http.MethodGet, "/auth/desktop/session", key, nil, &got); err != nil {
		return "", err
	}
	// Only a bare address, which goes into forms as it is.
	a, err := mail.ParseAddress(got.Email)
	if err != nil || a.Name != "" || a.Address != got.Email || len(got.Email) > maxEmail {
		return "", fault.New("seoaio.bad_answer")
	}
	return got.Email, nil
}

// Sites lists the websites of the workspace. It only reads.
func (Client) Sites(ctx context.Context, s Server, key secret.Text, workspaceID string) ([]Site, error) {
	c, err := client(s, false)
	if err != nil {
		return nil, err
	}
	defer c.CloseIdleConnections()
	var got []struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Domain string `json:"domain"`
		URL    string `json:"url"`
	}
	if err := call(ctx, c, s, http.MethodGet, "/workspaces/"+url.PathEscape(workspaceID)+"/sites", key, nil, &got); err != nil {
		return nil, err
	}
	out := make([]Site, 0, len(got))
	for _, g := range got {
		if g.ID == "" {
			return nil, fault.New("seoaio.bad_answer")
		}
		out = append(out, Site{ID: g.ID, Name: g.Name, Domain: g.Domain, URL: g.URL})
	}
	return out, nil
}

// AddLinks sends a reviewed batch, website by website. It works only with a ticket for
// exactly this batch, and once per ticket. SEOAIO skips links it knows, so a batch that
// stopped halfway can be sent again.
func (Client) AddLinks(ctx context.Context, ticket confirm.Ticket, s Server, key secret.Text, b Batch) (int, error) {
	if b.Server != s.URL {
		return 0, fault.New("confirm.changed") // the key belongs to another place
	}
	c, err := client(s, true)
	if err != nil {
		return 0, err
	}
	defer c.CloseIdleConnections()
	if err := ticket.Spend(b); err != nil {
		return 0, err
	}
	added := 0
	for _, g := range b.Groups {
		path := "/workspaces/" + url.PathEscape(b.WorkspaceID) + "/sites/" + url.PathEscape(g.SiteID) + "/placed-links"
		for start := 0; start < len(g.Links); start += chunk {
			rows := make([]map[string]string, 0, chunk)
			for _, l := range g.Links[start:min(start+chunk, len(g.Links))] {
				rows = append(rows, map[string]string{"sourceUrl": l.Source, "targetUrl": l.Target, "note": l.Note})
			}
			var got struct {
				Added int `json:"added"`
			}
			if err := call(ctx, c, s, http.MethodPost, path, key, map[string]any{"links": rows}, &got); err != nil {
				return added, err
			}
			added += got.Added
		}
	}
	return added, nil
}

// placementRequest is the body SEOAIO takes for a post for one place: a post, or what the
// profile says about the website.
type placementRequest struct {
	Place       Place        `json:"place"`
	Post        *placingPost `json:"post,omitempty"`
	About       *About       `json:"about,omitempty"`
	Instruction string       `json:"instruction"`
}

type placingPost struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	// Link is left out when the post has none: SEOAIO then links to the website.
	Link     string   `json:"link,omitempty"`
	LinkText string   `json:"linkText"`
	Tags     []string `json:"tags"`
}

func (o Order) path() string {
	return "/workspaces/" + url.PathEscape(o.WorkspaceID) + "/sites/" + url.PathEscape(o.SiteID) + "/placement-drafts"
}

func (o Order) request() placementRequest {
	r := placementRequest{Place: o.Place, About: o.About, Instruction: o.Instruction}
	if p := o.Post; p != nil {
		r.Post = &placingPost{Title: p.Title, Body: p.Body, Link: p.Link, LinkText: p.LinkText, Tags: p.Tags}
	}
	return r
}

// EstimateDraft asks SEOAIO what a post for a place will cost. SEOAIO reads the post to
// measure it and changes nothing; the person asks for the price, after seeing the order.
func (Client) EstimateDraft(ctx context.Context, s Server, key secret.Text, o Order) (Price, error) {
	if o.Server != s.URL {
		return Price{}, fault.New("confirm.changed")
	}
	c, err := client(s, true)
	if err != nil {
		return Price{}, err
	}
	defer c.CloseIdleConnections()
	var got struct {
		Expected *int64 `json:"expected"`
		Hold     *int64 `json:"hold"`
	}
	if err := call(ctx, c, s, http.MethodPost, o.path()+"/estimate", key, o.request(), &got); err != nil {
		return Price{}, err
	}
	if got.Expected == nil || got.Hold == nil || *got.Hold < 0 {
		return Price{}, fault.New("seoaio.bad_answer")
	}
	return Price{Expected: *got.Expected, Hold: *got.Hold}, nil
}

// WriteDraft has SEOAIO write a reviewed post, which costs credits. It works only with a
// ticket for exactly this order, and once per ticket. SEOAIO answers at once with its task.
func (Client) WriteDraft(ctx context.Context, ticket confirm.Ticket, s Server, key secret.Text, o Order) (Job, error) {
	if o.Server != s.URL {
		return Job{}, fault.New("confirm.changed")
	}
	c, err := client(s, true)
	if err != nil {
		return Job{}, err
	}
	defer c.CloseIdleConnections()
	if err := ticket.Spend(o); err != nil {
		return Job{}, err
	}
	var got task
	if err := call(ctx, c, s, http.MethodPost, o.path(), key, o.request(), &got); err != nil {
		return Job{}, err
	}
	return got.job()
}

// Job reads a task of SEOAIO. SEOAIO holds the answer up to wait seconds, until the task ends.
// It only reads.
func (Client) Job(ctx context.Context, s Server, key secret.Text, workspaceID, taskID string, wait int) (Job, error) {
	c, err := client(s, false)
	if err != nil {
		return Job{}, err
	}
	defer c.CloseIdleConnections()
	var got task
	path := "/workspaces/" + url.PathEscape(workspaceID) + "/tasks/" + url.PathEscape(taskID) + "?wait=" + strconv.Itoa(wait)
	if err := call(ctx, c, s, http.MethodGet, path, key, nil, &got); err != nil {
		return Job{}, err
	}
	return got.job()
}

// task is a task as SEOAIO describes it.
type task struct {
	ID           string `json:"id"`
	Status       string `json:"status"`
	Credits      int64  `json:"credits"`
	ErrorCode    string `json:"errorCode"`
	ErrorMessage string `json:"errorMessage"`
	Result       *struct {
		Title      string `json:"title"`
		Body       string `json:"body"`
		Format     string `json:"format"`
		Characters int    `json:"characters"`
		MaxLength  int    `json:"maxLength"`
	} `json:"result"`
}

func (t task) job() (Job, error) {
	j := Job{ID: t.ID, Status: t.Status, Credits: t.Credits, Problem: clip(or(t.ErrorMessage, t.ErrorCode), maxNote)}
	switch t.Status {
	case "queued", "running", "failed", "canceled":
	case "succeeded":
		r := t.Result
		if r == nil || strings.TrimSpace(r.Body) == "" || (r.Format != "plain" && r.Format != "markdown" && r.Format != "html") {
			return Job{}, fault.New("seoaio.bad_answer")
		}
		j.Result = &Result{Title: r.Title, Body: r.Body, Format: r.Format, Characters: r.Characters, MaxLength: r.MaxLength}
	default:
		return Job{}, fault.New("seoaio.bad_answer")
	}
	if t.ID == "" {
		return Job{}, fault.New("seoaio.bad_answer")
	}
	return j, nil
}

func or(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

// SignOut makes SEOAIO forget the key of this app.
func (Client) SignOut(ctx context.Context, s Server, key secret.Text) error {
	c, err := client(s, true)
	if err != nil {
		return err
	}
	defer c.CloseIdleConnections()
	return call(ctx, c, s, http.MethodDelete, "/auth/desktop/session", key, nil, nil)
}

// call does one request to the API of SEOAIO.
func call(ctx context.Context, c *http.Client, s Server, method, path string, key secret.Text, in, out any) error {
	var body []byte
	if in != nil {
		var err error
		if body, err = json.Marshal(in); err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, s.URL+"/api/v1"+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if s.Language != "" {
		req.Header.Set("Accept-Language", s.Language)
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if k := key.Reveal(); k != "" {
		req.Header.Set("Authorization", "Bearer "+k)
	}
	resp, err := c.Do(req)
	if err != nil {
		return reachError(err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, readErr := guard.ReadLimited(resp.Body, maxAnswer)
	switch {
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		return fault.New("seoaio.moved", resp.Header.Get("Location"))
	case resp.StatusCode >= 400:
		return refusal(resp.StatusCode, raw)
	case readErr != nil:
		return fault.New("seoaio.bad_answer").WithCause(readErr)
	case out == nil:
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fault.New("seoaio.bad_answer").WithCause(err)
	}
	return nil
}

func reachError(err error) error {
	switch {
	case errors.Is(err, guard.ErrPrivate):
		return fault.New("address.private").WithCause(err)
	case errors.Is(err, guard.ErrNotLocal):
		return fault.New("address.not_local").WithCause(err)
	}
	return fault.New("seoaio.unreachable").WithCause(err)
}

// refusal explains an error answer with the words of SEOAIO (RFC 9457).
func refusal(status int, raw []byte) error {
	var problem struct {
		Code   string `json:"code"`
		Detail string `json:"detail"`
	}
	_ = json.Unmarshal(raw, &problem)
	switch {
	case problem.Code == "auth.invalid_api_key":
		return fault.New("seoaio.signed_out")
	case problem.Detail == "":
		return fault.New("seoaio.refused", strconv.Itoa(status), "")
	}
	text := []rune(problem.Detail)
	if len(text) > 300 {
		text = text[:300]
	}
	return fault.New("seoaio.refused", strconv.Itoa(status), string(text))
}
