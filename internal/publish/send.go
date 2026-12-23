package publish

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"seoaio/desktop/internal/confirm"
	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/guard"
)

// This file holds every request of the package that changes something at a place: Send, for
// one reviewed post with its ticket, and SignIn, when the person connects an account.

// Send posts one reviewed text, once per ticket.
func (c Client) Send(ctx context.Context, t confirm.Ticket, a Access, s Submission) (Result, error) {
	if s.Kind != a.Spec.Kind || s.Endpoint != a.Base || s.AccountID != a.Account.ID {
		return Result{}, fault.New("confirm.changed") // the key belongs to another place
	}
	d, ok := drivers[s.Kind]
	if !ok || d.send == nil {
		return Result{}, fault.New("publish.not_api")
	}
	hc := client(c.Local, true)
	defer hc.CloseIdleConnections()
	if err := t.Spend(s); err != nil {
		return Result{}, err
	}
	r, err := d.send(ctx, hc, a, s)
	if err != nil {
		return Result{}, err
	}
	// The address is shown and opened later, so it must be a normal web address.
	if _, err := guard.ParseURL(r.URL); err != nil {
		r.URL = ""
	}
	return r, nil
}

// SignIn checks an account with the place. Some places hand out a key for a password, and
// Telegraph makes the account: this is the person's own request to connect.
func (c Client) SignIn(ctx context.Context, a Access, in SignIn) (Identity, error) {
	d, ok := drivers[a.Spec.Kind]
	if !ok || d.signIn == nil {
		return Identity{}, fault.New("publish.no_account_needed")
	}
	hc := client(c.Local, a.Spec.Sign != ByKey && a.Spec.Sign != ByBrowser || a.Spec.postReads)
	defer hc.CloseIdleConnections()
	return d.signIn(ctx, hc, a, in)
}

// deliver sends one request that changes something. When the place may have acted although the
// answer is no success, the error says so.
func deliver(ctx context.Context, c *http.Client, r call) (answer, error) {
	r.method = http.MethodPost
	a, maybeDone, err := do(ctx, c, r)
	if err == nil {
		err, maybeDone = check(a), a.status >= 500
	}
	if err != nil && maybeDone {
		return a, unsure(err)
	}
	return a, err
}

// postJSON sends JSON and reads the JSON answer. An answer of success that cannot be read
// still means that the post may be there.
func postJSON(ctx context.Context, c *http.Client, address string, header map[string]string, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	a, err := deliver(ctx, c, call{url: address, header: header, ctype: "application/json", body: body})
	if err != nil {
		return err
	}
	if out != nil {
		if err := json.Unmarshal(a.body, out); err != nil {
			return unsure(fault.New("publish.bad_answer").WithCause(err))
		}
	}
	return nil
}

// postForm sends a form and reads the JSON answer, as postJSON.
func postForm(ctx context.Context, c *http.Client, address string, header map[string]string, form url.Values, out any) (answer, error) {
	a, err := deliver(ctx, c, call{url: address, header: header, ctype: "application/x-www-form-urlencoded", body: []byte(form.Encode())})
	if err != nil {
		return a, err
	}
	if out != nil && strings.TrimSpace(string(a.body)) != "" {
		if err := json.Unmarshal(a.body, out); err != nil {
			return a, unsure(fault.New("publish.bad_answer").WithCause(err))
		}
	}
	return a, nil
}
