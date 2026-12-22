package seoaio

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"seoaio/desktop/internal/confirm"
	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/guard"
	"seoaio/desktop/internal/secret"
)

const (
	timeout   = 30 * time.Second
	maxAnswer = 4 << 20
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
	}
	if err := call(ctx, c, s, http.MethodGet, "/workspaces/"+url.PathEscape(workspaceID)+"/sites", key, nil, &got); err != nil {
		return nil, err
	}
	out := make([]Site, 0, len(got))
	for _, g := range got {
		out = append(out, Site{ID: g.ID, Name: g.Name, Domain: g.Domain})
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
