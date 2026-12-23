// Package update asks GitHub whether a newer release of the app exists. It only reads, when the
// app starts and when the person asks. It downloads and installs nothing: the person gets the new
// version in their browser.
//
// A release whose notes hold "[bắt buộc]" or "[required]" must be installed: the interface then
// stays closed until the person updates. A newer release without the mark is only offered.
package update

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/guard"
)

const (
	// Repository of the app on GitHub.
	Repository = "seoaio/seoaio-desktop"
	// Releases lists the newest releases of the app.
	Releases = "https://api.github.com/repos/" + Repository + "/releases?per_page=30"
	// pages is where every release of the app is shown and downloaded.
	pages = "https://github.com/" + Repository + "/releases/"

	timeout   = 15 * time.Second
	maxAnswer = 4 << 20
	maxNotes  = 4000
)

// marks in the notes of a release make it required.
var marks = []string{"[bắt buộc]", "[required]"}

// packages names the package of each system, as scripts/pack.sh makes them.
var packages = map[string]string{
	"darwin":  "seoaio-desktop-macos.zip",
	"windows": "seoaio-desktop-windows.zip",
	"linux":   "seoaio-desktop-linux.tar.gz",
}

// Release describes the newest release compared with the one that runs.
type Release struct {
	Current string `json:"current"`
	Latest  string `json:"latest"`
	// Newer is true when Latest is newer than Current.
	Newer bool `json:"newer"`
	// Required is true when a newer release is marked: the app may not be used before the update.
	Required bool `json:"required"`
	// Page shows the release on GitHub.
	Page string `json:"page"`
	// Download is the package for this system, or Page when there is none.
	Download  string    `json:"download"`
	Notes     string    `json:"notes"`
	Published time.Time `json:"published" ts_type:"string"`
}

// Checker reads the list of releases.
type Checker struct {
	// URL of the list; empty means Releases.
	URL string
	// LocalHosts lets a list on this computer answer, in tests.
	LocalHosts []string
}

type answer struct {
	Tag        string    `json:"tag_name"`
	Page       string    `json:"html_url"`
	Body       string    `json:"body"`
	Draft      bool      `json:"draft"`
	Prerelease bool      `json:"prerelease"`
	Published  time.Time `json:"published_at"`
	Assets     []asset   `json:"assets"`
}

type asset struct {
	Name     string `json:"name"`
	Download string `json:"browser_download_url"`
}

// Check compares the releases on GitHub with current, the version that runs on system (GOOS).
func (c Checker) Check(ctx context.Context, current, system string) (Release, error) {
	running, ok := parse(current)
	if !ok {
		return Release{}, fault.New("update.bad_version", current)
	}
	list, err := c.read(ctx)
	if err != nil {
		return Release{}, err
	}
	out := Release{Current: current, Latest: current, Page: pages}
	best := running
	for _, r := range list {
		v, ok := parse(r.Tag)
		if !ok || r.Draft || r.Prerelease || compare(v, running) <= 0 {
			continue
		}
		out.Newer = true
		out.Required = out.Required || required(r.Body)
		if compare(v, best) > 0 {
			best = v
			out.Latest = strings.TrimPrefix(r.Tag, "v")
			out.Page = own(r.Page, pages)
			out.Download = out.Page
			if i := slices.IndexFunc(r.Assets, func(a asset) bool { return a.Name == packages[system] }); i >= 0 {
				out.Download = own(r.Assets[i].Download, out.Page)
			}
			out.Notes = short(r.Body)
			out.Published = r.Published
		}
	}
	return out, nil
}

func (c Checker) read(ctx context.Context) ([]answer, error) {
	address := c.URL
	if address == "" {
		address = Releases
	}
	client := guard.NewClient(guard.Options{Timeout: timeout, LocalHosts: c.LocalHosts, StayPut: true})
	defer client.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, fault.New("update.unreachable").WithCause(err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	resp, err := client.Do(req)
	if err != nil {
		if errors.Is(err, guard.ErrPrivate) {
			return nil, fault.New("address.private").WithCause(err)
		}
		return nil, fault.New("update.unreachable").WithCause(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fault.New("update.refused", strconv.Itoa(resp.StatusCode))
	}
	raw, err := guard.ReadLimited(resp.Body, maxAnswer)
	if err != nil {
		return nil, fault.New("update.bad_answer").WithCause(err)
	}
	var list []answer
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, fault.New("update.bad_answer").WithCause(err)
	}
	return list, nil
}

// own keeps an address only when it leads to the releases of the app: the interface opens it.
func own(address, fallback string) string {
	if strings.HasPrefix(address, pages) && !strings.ContainsAny(address, " \"'<>\\") {
		return address
	}
	return fallback
}

func required(notes string) bool {
	lower := strings.ToLower(notes)
	return slices.ContainsFunc(marks, func(m string) bool { return strings.Contains(lower, m) })
}

func short(notes string) string {
	text := []rune(strings.TrimSpace(strings.ReplaceAll(notes, "\r\n", "\n")))
	if len(text) > maxNotes {
		return strings.TrimSpace(string(text[:maxNotes])) + "…"
	}
	return string(text)
}

// parse reads "1.2.3" or "v1.2.3". Anything after the third number makes it no version.
func parse(tag string) ([3]int, bool) {
	var v [3]int
	parts := strings.Split(strings.TrimPrefix(strings.TrimSpace(tag), "v"), ".")
	if len(parts) != len(v) {
		return v, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 || p != strconv.Itoa(n) {
			return v, false
		}
		v[i] = n
	}
	return v, true
}

func compare(a, b [3]int) int {
	for i := range a {
		if a[i] != b[i] {
			if a[i] < b[i] {
				return -1
			}
			return 1
		}
	}
	return 0
}
