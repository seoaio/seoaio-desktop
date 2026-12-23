package publish

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/guard"
)

const (
	timeout   = 30 * time.Second
	maxAnswer = 4 << 20
	maxWords  = 300
)

// Client reaches the places. Only SignIn and Send may change something there.
type Client struct {
	// Local lets tests reach servers on this computer. The app leaves it empty.
	Local []string
}

// driver is how the app talks with one kind of place. send and signIn get a client that may
// write; targets one that only reads.
type driver struct {
	signIn  func(ctx context.Context, c *http.Client, a Access, in SignIn) (Identity, error)
	targets func(ctx context.Context, c *http.Client, a Access) ([]Target, error)
	send    func(ctx context.Context, c *http.Client, a Access, s Submission) (Result, error)
}

// client is the only way to the places: no private networks, no redirects.
func client(local []string, writes bool) *http.Client {
	return guard.NewClient(guard.Options{Timeout: timeout, LocalHosts: local, Writes: writes, StayPut: true})
}

// Targets asks the place where a post can go. It only reads.
func (c Client) Targets(ctx context.Context, a Access) ([]Target, error) {
	d, ok := drivers[a.Spec.Kind]
	if !ok || d.targets == nil {
		return a.Account.Targets, nil
	}
	hc := client(c.Local, false)
	defer hc.CloseIdleConnections()
	return d.targets(ctx, hc, a)
}

// call is one request to a place.
type call struct {
	method string
	url    string
	header map[string]string
	ctype  string
	body   []byte
}

// answer is what a place said, whatever the status.
type answer struct {
	status int
	header http.Header
	body   []byte
}

// do sends one request. maybeDone tells whether the place may have acted although there is an
// error.
func do(ctx context.Context, c *http.Client, r call) (answer, bool, error) {
	req, err := http.NewRequestWithContext(ctx, r.method, r.url, bytes.NewReader(r.body))
	if err != nil {
		return answer{}, false, fault.New("address.invalid").WithCause(err)
	}
	// A repeated POST would post twice; without GetBody it cannot be repeated.
	req.GetBody = nil
	req.Header.Set("Accept", "application/json")
	for k, v := range r.header {
		req.Header.Set(k, v)
	}
	if r.ctype != "" {
		req.Header.Set("Content-Type", r.ctype)
	}
	resp, err := c.Do(req)
	if err != nil {
		var dial *net.OpError
		return answer{}, !errors.As(err, &dial) || dial.Op != "dial", reach(err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := guard.ReadLimited(resp.Body, maxAnswer)
	a := answer{status: resp.StatusCode, header: resp.Header, body: raw}
	if err != nil {
		return a, true, fault.New("publish.bad_answer").WithCause(err)
	}
	return a, true, nil
}

func reach(err error) error {
	switch {
	case errors.Is(err, guard.ErrPrivate):
		return fault.New("address.private").WithCause(err)
	case errors.Is(err, guard.ErrNotLocal):
		return fault.New("address.not_local").WithCause(err)
	}
	return fault.New("publish.unreachable").WithCause(err)
}

// check explains an answer that is not a success, with the place's own words if it gave any.
func check(a answer) error {
	switch {
	case a.status >= 200 && a.status < 300:
		return nil
	case a.status >= 300 && a.status < 400:
		return fault.New("publish.moved", a.header.Get("Location"))
	case a.status == http.StatusUnauthorized || a.status == http.StatusForbidden:
		if w := words(a.body); w != "" {
			return fault.New("publish.refused", strconv.Itoa(a.status), w)
		}
		return fault.New("publish.sign_in")
	case a.status == http.StatusTooManyRequests:
		return fault.New("publish.slow_down")
	case a.status >= 500:
		return fault.New("publish.trouble", a.status)
	}
	return fault.New("publish.refused", strconv.Itoa(a.status), words(a.body))
}

// words finds the message in the error of a place. Places say it in many ways.
func words(raw []byte) string {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return ""
	}
	return clip(message(v, 0), maxWords)
}

func message(v any, depth int) string {
	if depth > 3 {
		return ""
	}
	switch x := v.(type) {
	case string:
		return x
	case []any:
		parts := []string{}
		for _, e := range x {
			if m := message(e, depth+1); m != "" {
				parts = append(parts, m)
			}
		}
		return strings.Join(parts, " ")
	case map[string]any:
		for _, key := range []string{"message", "error_msg", "error_description", "errors", "error", "detail", "msg", "content"} {
			if m := message(x[key], depth+1); m != "" {
				return m
			}
		}
	}
	return ""
}

// get reads JSON from a place.
func get(ctx context.Context, c *http.Client, address string, header map[string]string, out any) error {
	a, _, err := do(ctx, c, call{method: http.MethodGet, url: address, header: header})
	if err != nil {
		return err
	}
	if err := check(a); err != nil {
		return err
	}
	return decode(a.body, out)
}

func decode(raw []byte, out any) error {
	if err := json.Unmarshal(raw, out); err != nil {
		return fault.New("publish.bad_answer").WithCause(err)
	}
	return nil
}

// unsure says that the place may have taken the post although the answer was no success.
func unsure(err error) error {
	return fault.New("publish.unsure").WithCause(errors.Join(ErrUnsure, err))
}

func bearer(key string) map[string]string { return map[string]string{"Authorization": "Bearer " + key} }
