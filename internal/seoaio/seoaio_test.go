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

	"seoaio/desktop/internal/confirm"
	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/link"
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
}

func newWebsite(t *testing.T) *website {
	w := &website{}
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
	mux.HandleFunc("GET /api/v1/workspaces/ws1/sites", func(rw http.ResponseWriter, r *http.Request) {
		if authorized(rw, r) {
			_, _ = io.WriteString(rw, `[{"id":"s1","name":"Đồi Gió","domain":"doigio.vn"},{"id":"s2","name":"Blog","domain":"blog.vn"}]`)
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

type watched []link.Link

func (w watched) List(context.Context) ([]link.Link, error) { return w, nil }

func newService(t *testing.T, links watched) (*Service, *secrettest.Vault) {
	db, _ := storetest.Open(t)
	vault := &secrettest.Vault{}
	return &Service{
		DB: db, Vault: vault, API: Client{}, Links: links, Desk: confirm.NewDesk(), Now: time.Now,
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
	_, err = s.ReviewLinks(t.Context(), "vi")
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
