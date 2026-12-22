package link

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/net/html/charset"

	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/guard"
)

const (
	pageTimeout = 25 * time.Second
	maxPage     = 8 << 20
)

// Anchor is a link found on a page.
type Anchor struct {
	URL  string
	Text string
	// Follow is false for rel nofollow, ugc and sponsored.
	Follow bool
}

// Page is what a check needs to know about a page.
type Page struct {
	// Gone means that the server says there is no such page (404 or 410).
	Gone bool
	// Nofollow means that the page tells search engines to follow none of its links.
	Nofollow bool
	Anchors  []Anchor
}

// Web is the Reader for real pages.
type Web struct{}

// Read downloads a page and lists its links.
func (Web) Read(ctx context.Context, address string, localHosts []string) (Page, error) {
	u, err := guard.ParseURL(address)
	if err != nil {
		return Page{}, fault.New("address.invalid").WithCause(err)
	}
	c := guard.NewClient(guard.Options{Timeout: pageTimeout, LocalHosts: localHosts})
	defer c.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return Page{}, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Accept", "text/html,application/xhtml+xml;q=0.9,*/*;q=0.1")
	resp, err := c.Do(req)
	if err != nil {
		return Page{}, unreachable(err)
	}
	defer func() { _ = resp.Body.Close() }()
	switch {
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		return Page{Gone: true}, nil
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests:
		return Page{}, fault.New("page.refused")
	case resp.StatusCode != http.StatusOK:
		return Page{}, fault.New("page.broken")
	}
	kind := resp.Header.Get("Content-Type")
	if media, _, err := mime.ParseMediaType(kind); err == nil && media != "text/html" && media != "application/xhtml+xml" {
		return Page{}, fault.New("page.not_html")
	}
	raw, err := guard.ReadLimited(resp.Body, maxPage)
	if errors.Is(err, guard.ErrTooLarge) {
		return Page{}, fault.New("page.too_large").WithCause(err)
	}
	if err != nil {
		return Page{}, fault.New("page.unreachable").WithCause(err)
	}
	return parse(raw, resp.Request.URL, kind, resp.Header.Values("X-Robots-Tag"))
}

func unreachable(err error) error {
	var dns *net.DNSError
	switch {
	case errors.Is(err, guard.ErrPrivate):
		return fault.New("address.private").WithCause(err)
	case errors.Is(err, guard.ErrNotLocal):
		return fault.New("address.not_local").WithCause(err)
	case errors.As(err, &dns) && dns.IsNotFound:
		// Also what a computer without internet says, so it proves nothing about the link.
		return fault.New("page.no_such_name").WithCause(err)
	}
	return fault.New("page.unreachable").WithCause(err)
}

func parse(raw []byte, base *url.URL, contentType string, robots []string) (Page, error) {
	r, err := charset.NewReader(bytes.NewReader(raw), contentType)
	if err != nil {
		return Page{}, fault.New("page.not_html").WithCause(err)
	}
	doc, err := html.Parse(r)
	if err != nil {
		return Page{}, fault.New("page.not_html").WithCause(err)
	}
	p := Page{Nofollow: slices.ContainsFunc(robots, headerNofollow)}
	baseSet := false
	var found []*html.Node
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch n.DataAtom {
		case atom.Base:
			// Only the first one counts, for every link of the page.
			if u, err := base.Parse(strings.TrimSpace(attr(n, "href"))); err == nil && !baseSet && attr(n, "href") != "" {
				base, baseSet = u, true
			}
		case atom.Meta:
			name := strings.ToLower(strings.TrimSpace(attr(n, "name")))
			if (name == "robots" || name == "googlebot") && nofollowRule(attr(n, "content")) {
				p.Nofollow = true
			}
		case atom.A, atom.Area:
			found = append(found, n)
		}
	}
	for _, n := range found {
		u, err := base.Parse(strings.TrimSpace(attr(n, "href")))
		if err != nil || attr(n, "href") == "" || (u.Scheme != "http" && u.Scheme != "https") {
			continue
		}
		rel := strings.Fields(strings.ToLower(attr(n, "rel")))
		p.Anchors = append(p.Anchors, Anchor{URL: u.String(), Text: text(n), Follow: !slices.ContainsFunc(rel, func(r string) bool {
			return r == "nofollow" || r == "ugc" || r == "sponsored"
		})})
	}
	return p, nil
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

const maxAnchorText = 200

// text returns the words of a link, or the description of its picture.
func text(n *html.Node) string {
	var b strings.Builder
	alt := attr(n, "alt")
	for d := range n.Descendants() {
		if d.Type == html.TextNode {
			b.WriteString(d.Data + " ")
		} else if d.DataAtom == atom.Img && alt == "" {
			alt = attr(d, "alt")
		}
	}
	words := strings.Fields(b.String())
	if len(words) == 0 {
		words = strings.Fields(alt)
	}
	out := []rune(strings.Join(words, " "))
	return string(out[:min(len(out), maxAnchorText)])
}

// nofollowRule reads "noindex, nofollow" and "none".
func nofollowRule(rules string) bool {
	return slices.ContainsFunc(strings.Split(strings.ToLower(rules), ","), func(r string) bool {
		r = strings.TrimSpace(r)
		return r == "nofollow" || r == "none"
	})
}

// headerNofollow reads an X-Robots-Tag, which may name the search engine it is meant for.
func headerNofollow(value string) bool {
	if bot, rules, ok := strings.Cut(value, ":"); ok && !strings.Contains(bot, ",") {
		switch strings.ToLower(strings.TrimSpace(bot)) {
		case "googlebot":
			return nofollowRule(rules)
		case "unavailable_after", "max-snippet", "max-image-preview", "max-video-preview":
			// A rule with a value, not the name of a search engine.
		default:
			return false
		}
	}
	return nofollowRule(value)
}
