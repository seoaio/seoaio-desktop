package link

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/store/storetest"
)

// here and there are websites on SEOAIO.
const here, there = "site-1", "site-2"

type sites []string

func (s sites) LocalHosts(context.Context) ([]string, error) { return s, nil }

const target = "https://mine.example/page"

// web is one page on another website whose answer the test chooses.
type web struct {
	*httptest.Server
	handler atomic.Pointer[http.HandlerFunc] // the server may still be reading it
	calls   atomic.Int32
}

func (w *web) answer(h http.HandlerFunc) { w.handler.Store(&h) }

func setup(t *testing.T, html string) (*Service, *web, *time.Time) {
	t.Helper()
	w := &web{}
	w.answer(page(html))
	w.Server = httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		w.calls.Add(1)
		(*w.handler.Load())(rw, r)
	}))
	t.Cleanup(w.Close)
	db, _ := storetest.Open(t)
	now := time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC)
	s := &Service{Repo: Storage{DB: db}, Reader: Web{}, Sites: sites{w.Listener.Addr().String()}, Now: func() time.Time { return now }}
	return s, w, &now
}

func page(html string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(html))
	}
}

func status(n int) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(n) }
}

func add(t *testing.T, s *Service, source string) string {
	t.Helper()
	got, err := s.Add(t.Context(), here, []NewLink{{Source: source, Target: target}})
	require.NoError(t, err)
	require.Equal(t, 1, got.Added)
	all, err := s.List(t.Context(), here)
	require.NoError(t, err)
	return all[0].ID
}

func check(t *testing.T, s *Service, now *time.Time, id string) Link {
	t.Helper()
	*now = now.Add(time.Hour)
	l, err := s.Check(t.Context(), id)
	require.NoError(t, err)
	stored, err := s.Repo.Get(t.Context(), id)
	require.NoError(t, err)
	require.Equal(t, stored, l)
	return l
}

func TestDofollowAndNofollow(t *testing.T) {
	const good = `<a href="https://mine.example/page">Trang <b>của tôi</b></a>`
	for name, c := range map[string]struct {
		html   string
		header []string
		want   State
	}{
		"plain":                     {good, nil, Dofollow},
		"noopener":                  {`<a rel="noopener noreferrer external" href="https://mine.example/page">x</a>`, nil, Dofollow},
		"nofollow":                  {`<a rel="nofollow" href="https://mine.example/page">x</a>`, nil, Nofollow},
		"ugc":                       {`<a rel="noopener UGC" href="https://mine.example/page">x</a>`, nil, Nofollow},
		"sponsored":                 {`<a rel="sponsored" href="https://mine.example/page">x</a>`, nil, Nofollow},
		"meta robots":               {`<meta name="robots" content="index, NoFollow">` + good, nil, Nofollow},
		"meta robots none":          {`<meta name="ROBOTS" content="none">` + good, nil, Nofollow},
		"meta googlebot":            {`<meta name="googlebot" content="nofollow">` + good, nil, Nofollow},
		"meta follow":               {`<meta name="robots" content="noindex, follow">` + good, nil, Dofollow},
		"header":                    {good, []string{"noindex, nofollow"}, Nofollow},
		"second header":             {good, []string{"noindex", "nofollow"}, Nofollow},
		"header for Google":         {good, []string{"googlebot: nofollow"}, Nofollow},
		"header for someone else":   {good, []string{"otherbot: nofollow"}, Dofollow},
		"header with a value rule":  {good, []string{"max-snippet:20, nofollow"}, Nofollow},
		"one good link is enough":   {`<a rel="nofollow" href="https://mine.example/page">x</a>` + good, nil, Dofollow},
		"other form of the address": {`<a href="http://www.mine.example/page/?utm_source=a#top">x</a>`, nil, Dofollow},
		"only in a comment":         {`<!-- ` + good + ` -->`, nil, Waiting},
		"other page":                {`<a href="https://mine.example/other">x</a>`, nil, Waiting},
		"lookalike":                 {`<a href="https://notmine.example/page">x</a><a href="https://mine.example.evil/page">x</a>`, nil, Waiting},
	} {
		t.Run(name, func(t *testing.T) {
			s, w, now := setup(t, "")
			w.answer(func(rw http.ResponseWriter, r *http.Request) {
				for _, h := range c.header {
					rw.Header().Add("X-Robots-Tag", h)
				}
				page("<html><head></head><body>"+c.html)(rw, r)
			})
			require.Equal(t, c.want, check(t, s, now, add(t, s, w.URL)).State)
		})
	}
}

func TestAnchorTextInOldEncodings(t *testing.T) {
	s, w, now := setup(t, "")
	w.answer(func(rw http.ResponseWriter, _ *http.Request) {
		rw.Header().Set("Content-Type", "text/html; charset=windows-1252")
		_, _ = rw.Write([]byte("<base href=\"https://mine.example/\"><a href=page>caf\xe9</a>"))
	})
	l := check(t, s, now, add(t, s, w.URL))
	require.Equal(t, "café", l.Anchor)
	require.Equal(t, Dofollow, l.State)
}

func TestTwoMissesInARowMeanLost(t *testing.T) {
	const with, without = `<a href="https://mine.example/page">x</a>`, `<p>nothing</p>`
	s, w, now := setup(t, with)
	id := add(t, s, w.URL)
	require.Equal(t, Dofollow, check(t, s, now, id).State)

	w.answer(page(without))
	l := check(t, s, now, id)
	require.Equal(t, Dofollow, l.State, "one miss changes nothing")
	require.Equal(t, 1, l.Misses)

	w.answer(page(with))
	require.Zero(t, check(t, s, now, id).Misses, "the row was broken")
	w.answer(page(without))
	require.Equal(t, Dofollow, check(t, s, now, id).State)
	w.answer(status(http.StatusNotFound))
	l = check(t, s, now, id)
	require.Equal(t, Lost, l.State, "a page that is gone has no link either")
	require.Equal(t, now.UTC(), l.LostAt.UTC())

	lostAt := *l.LostAt
	require.Equal(t, lostAt, *check(t, s, now, id).LostAt, "the day of the loss stays")
	w.answer(page(with))
	l = check(t, s, now, id)
	require.Equal(t, Dofollow, l.State, "it came back")
	require.Nil(t, l.LostAt)
}

func TestErrorsKeepTheLastState(t *testing.T) {
	s, w, now := setup(t, `<a rel="nofollow" href="https://mine.example/page">x</a>`)
	id := add(t, s, w.URL)
	require.Equal(t, Nofollow, check(t, s, now, id).State)
	good := *w.handler.Load()
	for want, answer := range map[string]http.HandlerFunc{
		"page.broken":      status(http.StatusInternalServerError),
		"page.refused":     status(http.StatusForbidden),
		"page.unreachable": func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) },
		"page.not_html": func(rw http.ResponseWriter, _ *http.Request) {
			rw.Header().Set("Content-Type", "application/pdf")
		},
		"page.too_large": func(rw http.ResponseWriter, _ *http.Request) {
			rw.Header().Set("Content-Type", "text/html")
			_, _ = rw.Write(make([]byte, maxPage+1))
		},
		"address.private": func(rw http.ResponseWriter, r *http.Request) {
			http.Redirect(rw, r, "http://127.0.0.1:1/", http.StatusFound)
		},
	} {
		w.answer(answer)
		for range 3 {
			l := check(t, s, now, id)
			require.Equal(t, Nofollow, l.State, want)
			require.Equal(t, want, l.Problem)
			require.Zero(t, l.Misses)
		}
	}
	w.answer(good)
	require.Empty(t, check(t, s, now, id).Problem)
}

func TestPrivatePagesNeedPermission(t *testing.T) {
	s, w, now := setup(t, `<a href="https://mine.example/page">x</a>`)
	s.Sites = sites{}
	id := add(t, s, w.URL)
	l := check(t, s, now, id)
	require.Equal(t, "address.private", l.Problem)
	require.Equal(t, Waiting, l.State)
	require.Zero(t, w.calls.Load())
}

func TestTwoClicksAreNotTwoMisses(t *testing.T) {
	s, w, now := setup(t, "")
	id := add(t, s, w.URL)
	check(t, s, now, id)
	_, err := s.Check(t.Context(), id)
	require.Equal(t, "link.checked_just_now", fault.CodeOf(err))
	n, err := s.CheckAll(t.Context(), here, func(int, int) {})
	require.NoError(t, err)
	require.Zero(t, n)
}

func TestCheckAll(t *testing.T) {
	s, w, now := setup(t, `<a href="https://mine.example/page">x</a>`)
	in := []NewLink{}
	for _, p := range strings.Fields("a b c d e f g h i") {
		in = append(in, NewLink{Source: w.URL + "/" + p, Target: target})
	}
	_, err := s.Add(t.Context(), here, in)
	require.NoError(t, err)
	last := 0
	n, err := s.CheckAll(t.Context(), here, func(done, total int) {
		require.Equal(t, last+1, done)
		require.Equal(t, len(in), total)
		last = done
	})
	require.NoError(t, err)
	require.Equal(t, len(in), n)
	all, err := s.List(t.Context(), here)
	require.NoError(t, err)
	for _, l := range all {
		require.Equal(t, Dofollow, l.State)
	}

	// Stopping keeps what is done and is not an error.
	*now = now.Add(time.Hour)
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	n, err = s.CheckAll(ctx, here, func(int, int) { stop() })
	require.NoError(t, err)
	require.Positive(t, n)
	require.Less(t, n, len(in))
}

func TestAdd(t *testing.T) {
	s, _, _ := setup(t, "")
	got, err := s.Add(t.Context(), here, []NewLink{{Source: "forum.example/a#post-1", Target: "mine.example"}, {Source: "https://FORUM.example/a", Target: "https://mine.example"}})
	require.NoError(t, err)
	require.Equal(t, Added{Added: 1, Known: 1}, got)
	for want, in := range map[string][]NewLink{
		"link.bad_line":       {{Source: "https://a.example", Target: "x y"}},
		"link.own_page":       {{Source: "https://www.mine.example/a", Target: "https://mine.example"}},
		"link.nothing_to_add": nil,
		"link.too_many":       make([]NewLink, maxLinks),
	} {
		_, err := s.Add(t.Context(), here, in)
		require.Equal(t, want, fault.CodeOf(err))
	}
	all, err := s.List(t.Context(), here)
	require.NoError(t, err)
	require.NoError(t, s.Delete(t.Context(), all[0].ID))
	require.Equal(t, "link.not_found", fault.CodeOf(s.Delete(t.Context(), all[0].ID)))
}

func TestLeadsTo(t *testing.T) {
	for _, c := range []struct {
		link, target string
		want         bool
	}{
		{"https://mine.example/any/page", "https://mine.example/", true}, // the home page stands for the whole website
		{"https://mine.example/?p=12", "https://mine.example/?p=12", true},
		{"https://mine.example/?p=12&utm_source=x", "https://mine.example/?p=12", true},
		{"https://mine.example/", "https://mine.example/?p=12", false},
		{"https://mine.example/?p=1", "https://mine.example/?p=12", false},
		{"https://mine.example:8443/a", "https://mine.example/a", false},
		{"https://blog.mine.example/a", "https://mine.example/a", false},
	} {
		u, err := url.Parse(c.link)
		require.NoError(t, err)
		w, err := url.Parse(c.target)
		require.NoError(t, err)
		require.Equal(t, c.want, leadsTo(u, w), c.link)
	}
}

// Links are watched for one website. Checking all of them checks those of that website only.
func TestLinksBelongToOneWebsite(t *testing.T) {
	s, _, _ := setup(t, `<a href="https://mine.example/">x</a>`)
	pair := []NewLink{{Source: "https://forum.example/a", Target: "https://mine.example/"}}
	got, err := s.Add(t.Context(), here, pair)
	require.NoError(t, err)
	require.Equal(t, 1, got.Added)
	got, err = s.Add(t.Context(), there, pair)
	require.NoError(t, err)
	require.Equal(t, 1, got.Added, "the same link may matter for another website")
	got, err = s.Add(t.Context(), there, pair)
	require.NoError(t, err)
	require.Equal(t, 1, got.Known)
	list, err := s.List(t.Context(), there)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Equal(t, there, list[0].SiteID)
}
