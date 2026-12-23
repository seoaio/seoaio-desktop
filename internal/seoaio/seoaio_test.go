package seoaio

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"seoaio/desktop/internal/adopt"
	"seoaio/desktop/internal/confirm"
	"seoaio/desktop/internal/directory"
	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/link"
	"seoaio/desktop/internal/post"
	"seoaio/desktop/internal/secret"
	"seoaio/desktop/internal/secret/secrettest"
	"seoaio/desktop/internal/store/storetest"
)

// website stands in for SEOAIO: the page where the person agrees, and the API.
type website struct {
	*httptest.Server
	mu        sync.Mutex
	challenge string
	redirect  string
	revoked   bool
	posts     [][]map[string]string
	signOuts  int
	// sites is the answer to the list of websites.
	sites string
	// plan is the plan in the answer about the key, empty like an older SEOAIO.
	plan string
	// person is the answer about who signed the app in; empty, SEOAIO is older and has no such answer.
	person string
	// estimates and orders are the bodies of the requests for a post for a place; task answers
	// the nth question about the task, and asks keeps the questions.
	estimates []map[string]any
	orders    []map[string]any
	task      func(n int) string
	asks      []string
}

const twoSites = `[{"id":"s1","name":"Đồi Gió","domain":"doigio.vn","url":"https://doigio.vn"},{"id":"s2","name":"Blog","domain":"blog.vn","url":"https://blog.vn"}]`

func (w *website) answerPerson(json string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.person = json
}

func (w *website) answerSites(json string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.sites = json
}

func newWebsite(t *testing.T) *website {
	w := &website{sites: twoSites}
	key := "seoaio_desktop_key"
	authorized := func(rw http.ResponseWriter, r *http.Request) bool {
		w.mu.Lock()
		defer w.mu.Unlock()
		if w.revoked || r.Header.Get("Authorization") != "Bearer "+key {
			rw.Header().Set("Content-Type", "application/problem+json")
			rw.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(rw, `{"code":"auth.invalid_api_key","detail":"API key không đúng hoặc đã bị thu hồi."}`)
			return false
		}
		return true
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/auth/desktop/token", func(rw http.ResponseWriter, r *http.Request) {
		var in struct{ Code, Verifier, RedirectURI string }
		require.NoError(t, json.NewDecoder(r.Body).Decode(&in))
		sum := sha256.Sum256([]byte(in.Verifier))
		w.mu.Lock()
		ok := in.Code == "code-1" && base64.RawURLEncoding.EncodeToString(sum[:]) == w.challenge && in.RedirectURI == w.redirect
		w.revoked = false
		w.mu.Unlock()
		if !ok {
			rw.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(rw, `{"code":"desktop.invalid_code","detail":"Mã đăng nhập không đúng."}`)
			return
		}
		_, _ = io.WriteString(rw, `{"key":"`+key+`","workspaceId":"ws1","workspaceName":"Xưởng Đồi Gió","device":"Laptop của Lan"}`)
	})
	mux.HandleFunc("GET /api/v1/key", func(rw http.ResponseWriter, r *http.Request) {
		if authorized(rw, r) {
			w.mu.Lock()
			plan := w.plan
			w.mu.Unlock()
			if plan != "" {
				plan = `,"plan":` + plan
			}
			_, _ = io.WriteString(rw, `{"workspaceId":"ws1","workspaceName":"Xưởng Đồi Gió (mới)","name":"SEOAIO Desktop","scopes":["read","write"],"credits":1250`+plan+`}`)
		}
	})
	mux.HandleFunc("GET /api/v1/workspaces/ws1/sites", func(rw http.ResponseWriter, r *http.Request) {
		if authorized(rw, r) {
			w.mu.Lock()
			defer w.mu.Unlock()
			_, _ = io.WriteString(rw, w.sites)
		}
	})
	mux.HandleFunc("POST /api/v1/workspaces/ws1/sites/s1/placed-links", func(rw http.ResponseWriter, r *http.Request) {
		if !authorized(rw, r) {
			return
		}
		var in struct{ Links []map[string]string }
		require.NoError(t, json.NewDecoder(r.Body).Decode(&in))
		w.mu.Lock()
		w.posts = append(w.posts, in.Links)
		w.mu.Unlock()
		rw.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(rw, `{"added":`+strconv.Itoa(len(in.Links)-1)+`}`)
	})
	drafts := func(into *[]map[string]any, answer string, status int) http.HandlerFunc {
		return func(rw http.ResponseWriter, r *http.Request) {
			if !authorized(rw, r) {
				return
			}
			var in map[string]any
			require.NoError(t, json.NewDecoder(r.Body).Decode(&in))
			w.mu.Lock()
			*into = append(*into, in)
			w.mu.Unlock()
			rw.WriteHeader(status)
			_, _ = io.WriteString(rw, answer)
		}
	}
	mux.HandleFunc("POST /api/v1/workspaces/ws1/sites/s1/placement-drafts/estimate", drafts(&w.estimates, `{"expected":617,"hold":3300}`, http.StatusOK))
	mux.HandleFunc("POST /api/v1/workspaces/ws1/sites/s1/placement-drafts", drafts(&w.orders, `{"id":"t1","kind":"placement.write","status":"queued","progress":0,"step":"","credits":0}`, http.StatusAccepted))
	mux.HandleFunc("GET /api/v1/workspaces/ws1/tasks/t1", func(rw http.ResponseWriter, r *http.Request) {
		if !authorized(rw, r) {
			return
		}
		w.mu.Lock()
		w.asks = append(w.asks, r.URL.RawQuery)
		answer := w.task(len(w.asks))
		w.mu.Unlock()
		_, _ = io.WriteString(rw, answer)
	})
	mux.HandleFunc("GET /api/v1/auth/desktop/session", func(rw http.ResponseWriter, r *http.Request) {
		if !authorized(rw, r) {
			return
		}
		w.mu.Lock()
		defer w.mu.Unlock()
		if w.person == "" {
			rw.WriteHeader(http.StatusMethodNotAllowed) // as an older SEOAIO, which knows only DELETE here
			return
		}
		_, _ = io.WriteString(rw, w.person)
	})
	mux.HandleFunc("DELETE /api/v1/auth/desktop/session", func(rw http.ResponseWriter, r *http.Request) {
		if authorized(rw, r) {
			w.mu.Lock()
			w.signOuts++
			w.revoked = true
			w.mu.Unlock()
			rw.WriteHeader(http.StatusNoContent)
		}
	})
	w.Server = httptest.NewServer(mux)
	t.Cleanup(w.Close)
	return w
}

// agree is the person pressing Allow: the browser goes back to the app with the code. A page
// that guessed the port but not the state is turned away first.
func (w *website) agree(t *testing.T, answer url.Values) func(string) error {
	return func(address string) error {
		u, err := url.Parse(address)
		require.NoError(t, err)
		require.Contains(t, []string{"/app/desktop", "/en/app/desktop"}, u.Path)
		q := u.Query()
		require.Len(t, q.Get("challenge"), 43)
		require.Equal(t, "Laptop của Lan", q.Get("device"))
		w.mu.Lock()
		w.challenge, w.redirect = q.Get("challenge"), q.Get("redirect")
		w.mu.Unlock()
		require.Regexp(t, `^http://127\.0\.0\.1:\d+/callback$`, q.Get("redirect"))

		guess, err := http.Get(q.Get("redirect") + "?code=stolen&state=guess")
		require.NoError(t, err)
		require.Equal(t, http.StatusBadRequest, guess.StatusCode)
		_ = guess.Body.Close()

		answer.Set("state", q.Get("state"))
		back, err := http.Get(q.Get("redirect") + "?" + answer.Encode())
		require.NoError(t, err)
		page, err := io.ReadAll(back.Body)
		require.NoError(t, err)
		_ = back.Body.Close()
		require.Contains(t, string(page), "SEOAIO Desktop")
		require.Contains(t, back.Header.Get("Content-Security-Policy"), "default-src 'none'")
		return nil
	}
}

// watched are the links of the website s1; the other websites have none.
type watched []link.Link

func (w watched) List(_ context.Context, siteID string) ([]link.Link, error) {
	if siteID != "s1" {
		return nil, nil
	}
	return w, nil
}

func newService(t *testing.T, links watched) (*Service, *secrettest.Vault) {
	db, _ := storetest.Open(t)
	vault := &secrettest.Vault{}
	return &Service{
		DB: db, Vault: vault, API: Client{}, Links: links, Earlier: adopt.Service{DB: db}, Desk: confirm.NewDesk(), Now: time.Now,
		Places: &directory.Service{Repo: directory.Storage{DB: db}}, Posts: &post.Service{Repo: post.Storage{DB: db}}, Profiles: &directory.Service{Repo: directory.Storage{DB: db}},
		Device: func() string { return "Laptop của Lan" },
	}, vault
}

func links() watched {
	out := watched{
		{Source: "https://other.vn/a", Target: "https://elsewhere.vn/"},  // not on SEOAIO
		{Source: "https://doigio.vn/blog", Target: "https://doigio.vn/"}, // from the website to itself
		{Source: "https://review.vn/doi-gio", Target: "https://www.doigio.vn/", Note: strings.Repeat("n", 400)},
	}
	for i := range 202 {
		out = append(out, link.Link{Source: "https://dir.vn/" + strconv.Itoa(i), Target: "https://doigio.vn/san-pham"})
	}
	return out
}

func TestSignInReviewSendAndSignOut(t *testing.T) {
	site := newWebsite(t)
	s, vault := newService(t, links())
	ctx := t.Context()

	before, err := s.Status(ctx)
	require.NoError(t, err)
	require.False(t, before.SignedIn)

	a, err := s.SignIn(ctx, site.URL+"/whatever", true, "vi", site.agree(t, url.Values{"code": {"code-1"}}))
	require.NoError(t, err)
	require.Equal(t, Account{SignedIn: true, Server: site.URL, AllowLocal: true, WorkspaceID: "ws1", WorkspaceName: "Xưởng Đồi Gió", Device: "Laptop của Lan", SignedInAt: a.SignedInAt}, a)
	key, err := vault.Get(keyName)
	require.NoError(t, err)
	require.Equal(t, "seoaio_desktop_key", key.Reveal())
	status, err := s.Status(ctx)
	require.NoError(t, err)
	require.True(t, status.SignedIn)
	require.Equal(t, "Xưởng Đồi Gió", status.WorkspaceName)

	// Nothing works before a website is chosen; with two of them, the person chooses.
	_, err = s.ReviewLinks(ctx, "vi")
	require.Equal(t, "seoaio.no_site", fault.CodeOf(err))
	overview, err := s.Overview(ctx, "vi")
	require.NoError(t, err)
	require.Nil(t, overview.Site)
	require.Equal(t, int64(1250), *overview.Credits)
	require.Equal(t, "Xưởng Đồi Gió (mới)", overview.Account.WorkspaceName, "the name as it is now on SEOAIO")
	require.Equal(t, []Site{{ID: "s1", Name: "Đồi Gió", Domain: "doigio.vn", URL: "https://doigio.vn"}, {ID: "s2", Name: "Blog", Domain: "blog.vn", URL: "https://blog.vn"}}, overview.Sites)
	require.Empty(t, overview.Problem)
	chosen, err := s.ChooseSite(ctx, "s1")
	require.NoError(t, err)
	require.Equal(t, "doigio.vn", chosen.Domain)

	// The review reads SEOAIO and sends nothing.
	review, err := s.ReviewLinks(ctx, "vi")
	require.NoError(t, err)
	require.Equal(t, 2, review.Skipped)
	require.Len(t, review.Batch.Groups, 1)
	require.Equal(t, "s1", review.Batch.Groups[0].SiteID)
	require.Len(t, review.Batch.Groups[0].Links, 203)
	require.Len(t, []rune(review.Batch.Groups[0].Links[0].Note), maxNote)
	require.Empty(t, site.posts)

	_, err = s.SendLinks(ctx, "made-up", "vi")
	require.Equal(t, "confirm.missing", fault.CodeOf(err))
	require.Empty(t, site.posts)
	sent, err := s.SendLinks(ctx, review.Token, "vi")
	require.NoError(t, err)
	require.Equal(t, Sent{Added: 201, Known: 2}, sent)
	require.Len(t, site.posts, 2, "at most 200 links a request")
	require.Len(t, site.posts[0], 200)
	_, err = s.SendLinks(ctx, review.Token, "vi")
	require.Equal(t, "confirm.missing", fault.CodeOf(err), "a token is good once")

	out, err := s.SignOut(ctx, "vi")
	require.NoError(t, err)
	require.True(t, out.Everywhere)
	require.Equal(t, 1, site.signOuts)
	_, err = vault.Get(keyName)
	require.Equal(t, "secret.missing", fault.CodeOf(err))
	status, err = s.Status(ctx)
	require.NoError(t, err)
	require.Equal(t, Account{Server: site.URL, AllowLocal: true}, status, "the address stays for next time")
	_, err = s.ReviewLinks(ctx, "vi")
	require.Equal(t, "seoaio.not_signed_in", fault.CodeOf(err))
}

func TestAKeyRevokedOnTheWebsiteSignsTheAppOut(t *testing.T) {
	site := newWebsite(t)
	s, _ := newService(t, links())
	_, err := s.SignIn(t.Context(), site.URL, true, "vi", site.agree(t, url.Values{"code": {"code-1"}}))
	require.NoError(t, err)
	site.mu.Lock()
	site.revoked = true
	site.mu.Unlock()
	_, err = s.Overview(t.Context(), "vi")
	require.Equal(t, "seoaio.signed_out", fault.CodeOf(err))
	status, err := s.Status(t.Context())
	require.NoError(t, err)
	require.False(t, status.SignedIn)
}

func TestSigningOutWithoutSEOAIOForgetsTheKeyHere(t *testing.T) {
	site := newWebsite(t)
	s, vault := newService(t, links())
	_, err := s.SignIn(t.Context(), site.URL, true, "vi", site.agree(t, url.Values{"code": {"code-1"}}))
	require.NoError(t, err)
	site.Close()
	out, err := s.SignOut(t.Context(), "vi")
	require.NoError(t, err)
	require.False(t, out.Everywhere)
	_, err = vault.Get(keyName)
	require.Equal(t, "secret.missing", fault.CodeOf(err))
}

func TestSignInEndsWithoutAKey(t *testing.T) {
	site := newWebsite(t)
	s, vault := newService(t, nil)
	ctx := t.Context()

	_, err := s.SignIn(ctx, site.URL, true, "en", site.agree(t, url.Values{"error": {"access_denied"}}))
	require.Equal(t, "seoaio.denied", fault.CodeOf(err))

	_, err = s.SignIn(ctx, site.URL, true, "vi", site.agree(t, url.Values{"code": {"code-2"}}))
	require.Equal(t, "seoaio.refused", fault.CodeOf(err), "SEOAIO refuses a code it did not give")

	_, err = s.SignIn(ctx, site.URL, true, "vi", func(string) error {
		_, again := s.SignIn(ctx, site.URL, true, "vi", func(string) error { return nil })
		require.Equal(t, "seoaio.busy", fault.CodeOf(again), "one sign-in at a time")
		s.CancelSignIn()
		return nil
	})
	require.Equal(t, "seoaio.cancelled", fault.CodeOf(err))

	browsed := false
	_, err = s.SignIn(ctx, "http://seoaio.example", false, "vi", func(string) error { browsed = true; return nil })
	require.Equal(t, "seoaio.needs_https", fault.CodeOf(err))
	require.False(t, browsed)

	_, err = vault.Get(keyName)
	require.Equal(t, "secret.missing", fault.CodeOf(err))
}

func TestTheEnglishPageIsAskedForInEnglish(t *testing.T) {
	s := Server{URL: "https://seoaio.vn"}
	require.Equal(t, "https://seoaio.vn/en/app/desktop", s.page("en"))
	require.Equal(t, "https://seoaio.vn/app/desktop", s.page("vi"))
	got, err := parseServer(" https://SEOAIO.vn/app/x ", false, "vi")
	require.NoError(t, err)
	require.Equal(t, "https://seoaio.vn", got.URL)
}

func TestAddLinksDemandsATicketForThisBatch(t *testing.T) {
	site := newWebsite(t)
	b := Batch{Server: site.URL, WorkspaceID: "ws1", Groups: []Group{{SiteID: "s1", Links: []Line{{Source: "https://a.vn/", Target: "https://doigio.vn/"}}}}}
	server := Server{URL: site.URL, Local: true}
	_, err := Client{}.AddLinks(t.Context(), confirm.Ticket{}, server, secret.NewText("seoaio_desktop_key"), b)
	require.Equal(t, "confirm.missing", fault.CodeOf(err))
	desk := confirm.NewDesk()
	token, err := desk.Issue(subject, b)
	require.NoError(t, err)
	ticket, err := desk.Redeem(token, b)
	require.NoError(t, err)
	other := b
	other.Server = "https://elsewhere.example"
	_, err = Client{}.AddLinks(t.Context(), ticket, server, secret.NewText("seoaio_desktop_key"), other)
	require.Equal(t, "confirm.changed", fault.CodeOf(err))
	require.Empty(t, site.posts)
}

func signedIn(t *testing.T) (*website, *Service) {
	t.Helper()
	site := newWebsite(t)
	s, _ := newService(t, links())
	_, err := s.SignIn(t.Context(), site.URL, true, "vi", site.agree(t, url.Values{"code": {"code-1"}}))
	require.NoError(t, err)
	return site, s
}

// The app works for one website. The only one is chosen by itself, a choice is remembered for
// the workspace, and a website that left the workspace is no choice any more.
func TestTheWebsiteToWorkOn(t *testing.T) {
	ctx := t.Context()
	site, s := signedIn(t)
	_, err := s.Site(ctx)
	require.Equal(t, "seoaio.no_site", fault.CodeOf(err))
	_, err = s.ChooseSite(ctx, "s2")
	require.Equal(t, "seoaio.unknown_site", fault.CodeOf(err), "the websites are known after the overview")

	site.answerSites(`[{"id":"s2","name":"Blog","domain":"blog.vn"}]`)
	overview, err := s.Overview(ctx, "vi")
	require.NoError(t, err)
	require.Equal(t, "s2", overview.Site.ID)
	got, err := s.Site(ctx)
	require.NoError(t, err)
	require.Equal(t, "blog.vn", got.Domain)

	site.answerSites(twoSites)
	overview, err = s.Overview(ctx, "vi")
	require.NoError(t, err)
	require.Equal(t, "s2", overview.Site.ID, "kept while it is in the workspace")

	// Signing in again chooses again, and finds the choice of last time in this workspace.
	_, err = s.SignIn(ctx, site.URL, true, "vi", site.agree(t, url.Values{"code": {"code-1"}}))
	require.NoError(t, err)
	_, err = s.Site(ctx)
	require.Equal(t, "seoaio.no_site", fault.CodeOf(err))
	overview, err = s.Overview(ctx, "vi")
	require.NoError(t, err)
	require.Equal(t, "s2", overview.Site.ID)

	site.answerSites(`[{"id":"s1","name":"Đồi Gió","domain":"doigio.vn"},{"id":"s3","name":"Mới","domain":"moi.vn"}]`)
	overview, err = s.Overview(ctx, "vi")
	require.NoError(t, err)
	require.Nil(t, overview.Site)
	_, err = s.Site(ctx)
	require.Equal(t, "seoaio.no_site", fault.CodeOf(err))

	_, err = s.SignOut(ctx, "vi")
	require.NoError(t, err)
	_, err = s.Site(ctx)
	require.Equal(t, "seoaio.not_signed_in", fault.CodeOf(err))
	_, err = s.ChooseSite(ctx, "s1")
	require.Equal(t, "seoaio.not_signed_in", fault.CodeOf(err))
	_, err = s.Overview(ctx, "vi")
	require.Equal(t, "seoaio.not_signed_in", fault.CodeOf(err))
}

// Without SEOAIO the app still works, with the websites of the last visit and no credits.
func TestOverviewWithoutSEOAIO(t *testing.T) {
	ctx := t.Context()
	site, s := signedIn(t)
	_, err := s.Overview(ctx, "vi")
	require.NoError(t, err)
	_, err = s.ChooseSite(ctx, "s1")
	require.NoError(t, err)
	site.Close()
	overview, err := s.Overview(ctx, "vi")
	require.NoError(t, err)
	require.Equal(t, "seoaio.unreachable", overview.Problem)
	require.Nil(t, overview.Credits)
	require.Len(t, overview.Sites, 2)
	require.Equal(t, "s1", overview.Site.ID)
	require.True(t, overview.Account.SignedIn)
}

// The app learns the plan of the workspace with its credits and keeps it for working offline.
// Signing in again forgets it: the workspace may be another one.
func TestThePlanOfTheWorkspace(t *testing.T) {
	ctx := t.Context()
	site, s := signedIn(t)
	overview, err := s.Overview(ctx, "vi")
	require.NoError(t, err)
	require.Equal(t, Plan{}, overview.Plan, "an older SEOAIO says nothing: the app counts it as free")

	site.mu.Lock()
	site.plan = `{"code":"growth","name":"Growth","paidFeatures":true}`
	site.mu.Unlock()
	overview, err = s.Overview(ctx, "vi")
	require.NoError(t, err)
	require.Equal(t, Plan{Code: "growth", Name: "Growth", Paid: true}, overview.Plan)
	paid, err := s.Paid(ctx)
	require.NoError(t, err)
	require.True(t, paid)

	site.Close()
	overview, err = s.Overview(ctx, "vi")
	require.NoError(t, err)
	require.Equal(t, "seoaio.unreachable", overview.Problem)
	require.Equal(t, Plan{Code: "growth", Name: "Growth", Paid: true}, overview.Plan, "as at the last visit")

	again := newWebsite(t)
	_, err = s.SignIn(ctx, again.URL, true, "vi", again.agree(t, url.Values{"code": {"code-1"}}))
	require.NoError(t, err)
	paid, err = s.Paid(ctx)
	require.NoError(t, err)
	require.False(t, paid, "the plan of the workspace before does not carry over")
	again.mu.Lock()
	again.plan = `{"code":"free","name":"Free","paidFeatures":false}`
	again.mu.Unlock()
	overview, err = s.Overview(ctx, "vi")
	require.NoError(t, err)
	require.Equal(t, Plan{Code: "free", Name: "Free"}, overview.Plan)
	_, err = s.SignOut(ctx, "vi")
	require.NoError(t, err)
	plan, err := s.Plan(ctx)
	require.NoError(t, err)
	require.Equal(t, Plan{}, plan)
}

// The app learns the email of the person who signed it in and keeps it for working offline. A
// profile without an email of its own has it. Signing in again, or out, forgets it.
func TestTheEmailOfThePersonWhoSignedIn(t *testing.T) {
	ctx := t.Context()
	site, s := signedIn(t)
	places := &directory.Service{Repo: directory.Storage{DB: s.DB}, Person: s}
	email := func(siteID string) string {
		t.Helper()
		p, err := places.Profile(ctx, siteID)
		require.NoError(t, err)
		return p.Email
	}
	overview, err := s.Overview(ctx, "vi")
	require.NoError(t, err)
	require.Empty(t, overview.Problem, "an older SEOAIO does not say, and that is no problem")
	require.Empty(t, email("s1"))

	site.answerPerson(`{"email":"lan@doigio.vn"}`)
	_, err = s.Overview(ctx, "vi")
	require.NoError(t, err)
	require.Equal(t, "lan@doigio.vn", email("s1"))
	require.NoError(t, places.SaveProfile(ctx, "s2", directory.Profile{Email: "hello@blog.vn"}))
	require.Equal(t, "hello@blog.vn", email("s2"), "the email of the profile comes first")

	// Only a bare address goes into forms; another answer leaves the last one.
	for _, odd := range []string{`{"email":"Lan <lan2@doigio.vn>"}`, `{"email":""}`, `{"email":"lan2@doigio.vn\r\nBcc: x@evil.vn"}`, `{}`} {
		site.answerPerson(odd)
		overview, err = s.Overview(ctx, "vi")
		require.NoError(t, err)
		require.Empty(t, overview.Problem, odd)
		require.Equal(t, "lan@doigio.vn", email("s1"), odd)
	}

	site.Close()
	overview, err = s.Overview(ctx, "vi")
	require.NoError(t, err)
	require.Equal(t, "seoaio.unreachable", overview.Problem)
	require.Equal(t, "lan@doigio.vn", email("s1"), "as at the last visit")

	again := newWebsite(t)
	_, err = s.SignIn(ctx, again.URL, true, "vi", again.agree(t, url.Values{"code": {"code-1"}}))
	require.NoError(t, err)
	require.Empty(t, email("s1"), "another person may have signed in")
	again.answerPerson(`{"email":"minh@doigio.vn"}`)
	_, err = s.Overview(ctx, "vi")
	require.NoError(t, err)
	require.Equal(t, "minh@doigio.vn", email("s1"))
	_, err = s.SignOut(ctx, "vi")
	require.NoError(t, err)
	require.Empty(t, email("s1"))
}

// Work kept before signing in was required is counted, and moved when the person asks.
func TestEarlierWorkIsCountedAndMoved(t *testing.T) {
	ctx := t.Context()
	_, s := signedIn(t)
	_, err := s.DB.ExecContext(ctx, "INSERT INTO post (id, title, body, created_at, updated_at) VALUES ('p1', 'Bài', '', 1, 1)")
	require.NoError(t, err)
	overview, err := s.Overview(ctx, "vi")
	require.NoError(t, err)
	require.Equal(t, adopt.Counts{Posts: 1}, overview.Earlier)
	_, err = s.Adopt(ctx)
	require.Equal(t, "seoaio.no_site", fault.CodeOf(err))
	_, err = s.ChooseSite(ctx, "s2")
	require.NoError(t, err)
	moved, err := s.Adopt(ctx)
	require.NoError(t, err)
	require.Equal(t, 1, moved.Posts)
	var owner string
	require.NoError(t, s.DB.QueryRowContext(ctx, "SELECT site_id FROM post WHERE id = 'p1'").Scan(&owner))
	require.Equal(t, "s2", owner)
}
