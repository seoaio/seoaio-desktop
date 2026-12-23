package update

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/guard"
)

type rel struct {
	Tag        string  `json:"tag_name"`
	Page       string  `json:"html_url"`
	Body       string  `json:"body"`
	Draft      bool    `json:"draft"`
	Prerelease bool    `json:"prerelease"`
	Published  string  `json:"published_at"`
	Assets     []asset `json:"assets"`
}

func release(tag, body string) rel {
	page := pages + "tag/" + tag
	return rel{
		Tag: tag, Page: page, Body: body, Published: "2026-12-23T08:00:00Z",
		Assets: []asset{
			{Name: "seoaio-desktop-macos.zip", Download: pages + "download/" + tag + "/seoaio-desktop-macos.zip"},
			{Name: "seoaio-desktop-windows.zip", Download: pages + "download/" + tag + "/seoaio-desktop-windows.zip"},
			{Name: "SHA256SUMS.txt", Download: pages + "download/" + tag + "/SHA256SUMS.txt"},
		},
	}
}

// github answers with the releases, newest first, as GitHub does.
func github(t *testing.T, status int, list ...rel) Checker {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.Header.Get("Accept") != "application/vnd.github+json" || r.Header.Get("User-Agent") != guard.Agent {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(list)
	}))
	t.Cleanup(s.Close)
	u, err := url.Parse(s.URL)
	require.NoError(t, err)
	return Checker{URL: s.URL + "/repos/seoaio/seoaio-desktop/releases", LocalHosts: []string{guard.HostPort(u)}}
}

// It reads only the list of GitHub, and only of this app.
func TestItAsksGitHubOnly(t *testing.T) {
	u, err := url.Parse(Releases)
	require.NoError(t, err)
	require.Equal(t, "https", u.Scheme)
	require.Equal(t, "api.github.com", u.Host)
	require.Equal(t, "/repos/seoaio/seoaio-desktop/releases", u.Path)
}

func TestNewerReleaseIsOffered(t *testing.T) {
	c := github(t, http.StatusOK, release("v1.0.2", "Sửa lỗi nhỏ.\r\n- Một"), release("v1.0.1", ""), release("v1.0.0", ""))
	got, err := c.Check(t.Context(), "1.0.1", "darwin")
	require.NoError(t, err)
	require.Equal(t, Release{
		Current: "1.0.1", Latest: "1.0.2", Newer: true, Required: false,
		Page:      pages + "tag/v1.0.2",
		Download:  pages + "download/v1.0.2/seoaio-desktop-macos.zip",
		Notes:     "Sửa lỗi nhỏ.\n- Một",
		Published: time.Date(2026, 12, 23, 8, 0, 0, 0, time.UTC),
		// No signed checksums: offered for download only.
		files: files{name: "seoaio-desktop-macos.zip", pack: pages + "download/v1.0.2/seoaio-desktop-macos.zip", sums: pages + "download/v1.0.2/SHA256SUMS.txt"},
	}, got)

	got, err = c.Check(t.Context(), "1.0.1", "windows")
	require.NoError(t, err)
	require.Equal(t, pages+"download/v1.0.2/seoaio-desktop-windows.zip", got.Download)

	// No package for Linux in this release: the page of the release, where all of them are.
	got, err = c.Check(t.Context(), "1.0.1", "linux")
	require.NoError(t, err)
	require.Equal(t, got.Page, got.Download)
}

func TestUpToDate(t *testing.T) {
	c := github(t, http.StatusOK, release("v1.0.1", "[bắt buộc] đã cài rồi"), release("v1.0.0", "[required]"))
	got, err := c.Check(t.Context(), "1.0.1", "darwin")
	require.NoError(t, err)
	require.Equal(t, Release{Current: "1.0.1", Latest: "1.0.1", Page: pages}, got)

	// A version newer than every release: a build of the next one.
	got, err = c.Check(t.Context(), "1.1.0", "darwin")
	require.NoError(t, err)
	require.False(t, got.Newer)
}

// Someone who skipped a required release must update, even when the newest one is not marked.
func TestASkippedRequiredReleaseCounts(t *testing.T) {
	c := github(t, http.StatusOK, release("v1.2.0", "Thêm tính năng."), release("v1.1.0", "Đổi cách đăng nhập. [Bắt buộc]"), release("v1.0.2", ""))
	got, err := c.Check(t.Context(), "1.0.1", "darwin")
	require.NoError(t, err)
	require.True(t, got.Newer)
	require.True(t, got.Required)
	require.Equal(t, "1.2.0", got.Latest)
	require.Equal(t, "Thêm tính năng.", got.Notes)

	got, err = c.Check(t.Context(), "1.1.0", "darwin")
	require.NoError(t, err)
	require.True(t, got.Newer)
	require.False(t, got.Required, "already installed")

	c = github(t, http.StatusOK, release("v2.0.0", "Breaking change [REQUIRED]"))
	got, err = c.Check(t.Context(), "1.0.1", "darwin")
	require.NoError(t, err)
	require.True(t, got.Required)
}

func TestDraftsPrereleasesAndOddTagsAreLeftOut(t *testing.T) {
	draft, pre, odd := release("v9.0.0", "[required]"), release("v8.0.0", "[required]"), release("v7.0.0-beta", "[required]")
	draft.Draft, pre.Prerelease = true, true
	c := github(t, http.StatusOK, draft, pre, odd, release("1.0.3", ""))
	got, err := c.Check(t.Context(), "1.0.1", "darwin")
	require.NoError(t, err)
	require.Equal(t, "1.0.3", got.Latest)
	require.False(t, got.Required)
}

// The interface opens these addresses, so they lead to the releases of the app or nowhere else.
func TestForeignAddressesAreNotOpened(t *testing.T) {
	r := release("v1.0.2", "")
	r.Page = "https://example.com/phish"
	r.Assets[0].Download = "https://example.com/seoaio-desktop-macos.zip"
	got, err := github(t, http.StatusOK, r).Check(t.Context(), "1.0.1", "darwin")
	require.NoError(t, err)
	require.Equal(t, pages, got.Page)
	require.Equal(t, pages, got.Download)

	r = release("v1.0.2", "")
	r.Assets[0].Download = pages + `download/v1.0.2/a"b.zip`
	got, err = github(t, http.StatusOK, r).Check(t.Context(), "1.0.1", "darwin")
	require.NoError(t, err)
	require.Equal(t, got.Page, got.Download)
}

func TestLongNotesAreCut(t *testing.T) {
	got, err := github(t, http.StatusOK, release("v1.0.2", strings.Repeat("ă", maxNotes+50))).Check(t.Context(), "1.0.1", "darwin")
	require.NoError(t, err)
	require.Len(t, []rune(got.Notes), maxNotes+1)
}

func TestFailures(t *testing.T) {
	_, err := github(t, http.StatusForbidden).Check(t.Context(), "1.0.1", "darwin")
	require.Equal(t, "update.refused", fault.CodeOf(err))

	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("<html>")) }))
	t.Cleanup(s.Close)
	u, _ := url.Parse(s.URL)
	_, err = Checker{URL: s.URL, LocalHosts: []string{guard.HostPort(u)}}.Check(t.Context(), "1.0.1", "darwin")
	require.Equal(t, "update.bad_answer", fault.CodeOf(err))

	// Without permission, an address on this computer is refused.
	_, err = Checker{URL: s.URL}.Check(t.Context(), "1.0.1", "darwin")
	require.Equal(t, "address.private", fault.CodeOf(err))

	_, err = Checker{URL: s.URL}.Check(t.Context(), "dev", "darwin")
	require.Equal(t, "update.bad_version", fault.CodeOf(err))
}

func TestParse(t *testing.T) {
	for tag, want := range map[string]bool{"v1.2.3": true, "1.2.3": true, "1.2": false, "1.2.3.4": false, "1.2.3-beta": false, "01.2.3": false, "v1.-2.3": false, "": false} {
		_, ok := parse(tag)
		require.Equal(t, want, ok, tag)
	}
	a, _ := parse("1.10.0")
	b, _ := parse("1.9.9")
	require.Equal(t, 1, compare(a, b))
	require.Equal(t, -1, compare(b, a))
	require.Equal(t, 0, compare(a, a))
}
