package link

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/store"
	"seoaio/desktop/internal/website"
)

const (
	maxLinks = 5000
	// A link is reported as lost after this many checks in a row without it, because pages
	// are often broken for an hour.
	missesUntilLost = 2
	// Two clicks in a row must not count as two misses.
	pause = time.Minute
	// Pages opened at the same time during "check all".
	atOnce = 4
)

// Service holds the usecases.
type Service struct {
	Repo   Repository
	Reader Reader
	Sites  LocalSites
	Now    func() time.Time

	running sync.Mutex
}

// Added is the result of an import.
type Added struct {
	Added int `json:"added"`
	// Known counts links that are watched already.
	Known int `json:"known"`
}

// List returns the links for one website on SEOAIO: lost ones first, then the latest first.
func (s *Service) List(ctx context.Context, siteID string) ([]Link, error) {
	return s.Repo.List(ctx, siteID)
}

func bare(host string) string { return strings.TrimPrefix(strings.ToLower(host), "www.") }

// Add starts watching links for one website on SEOAIO. Links that are watched already are skipped.
func (s *Service) Add(ctx context.Context, siteID string, in []NewLink) (Added, error) {
	have, err := s.Repo.List(ctx, siteID)
	if err != nil {
		return Added{}, err
	}
	if len(have)+len(in) > maxLinks {
		return Added{}, fault.New("link.too_many", maxLinks)
	}
	links := make([]Link, 0, len(in))
	for i, n := range in {
		source, err := website.Address(n.Source)
		if err != nil {
			return Added{}, fault.New("link.bad_line", i+1, n.Source).WithCause(err)
		}
		target, err := website.Address(n.Target)
		if err != nil {
			return Added{}, fault.New("link.bad_line", i+1, n.Target).WithCause(err)
		}
		if bare(source.Hostname()) == bare(target.Hostname()) {
			return Added{}, fault.New("link.own_page", i+1)
		}
		source.Fragment, target.Fragment = "", ""
		links = append(links, Link{ID: store.NewID(), SiteID: siteID, Source: source.String(), Target: target.String(), Note: strings.TrimSpace(n.Note), State: Waiting, CreatedAt: s.Now()})
	}
	if len(links) == 0 {
		return Added{}, fault.New("link.nothing_to_add")
	}
	added, err := s.Repo.Add(ctx, links)
	return Added{Added: added, Known: len(links) - added}, err
}

// Delete stops watching a link.
func (s *Service) Delete(ctx context.Context, id string) error { return s.Repo.Delete(ctx, id) }

func (s *Service) rested(l Link) bool {
	return l.CheckedAt == nil || s.Now().Sub(*l.CheckedAt) >= pause
}

// Check looks at one link now.
func (s *Service) Check(ctx context.Context, id string) (Link, error) {
	l, err := s.Repo.Get(ctx, id)
	if err != nil {
		return Link{}, err
	}
	if !s.rested(l) {
		return Link{}, fault.New("link.checked_just_now")
	}
	local, err := s.Sites.LocalHosts(ctx)
	if err != nil {
		return Link{}, err
	}
	l = s.look(ctx, l, local)
	if err := ctx.Err(); err != nil {
		return Link{}, err // the answer was cut off
	}
	return l, s.Repo.SaveCheck(ctx, l)
}

// CheckAll looks at every link of one website once, except those checked within the last
// minute. It reports each finished link to progress and returns how many it checked.
func (s *Service) CheckAll(ctx context.Context, siteID string, progress func(done, total int)) (int, error) {
	if !s.running.TryLock() {
		return 0, fault.New("link.check_running")
	}
	defer s.running.Unlock()
	all, err := s.Repo.List(ctx, siteID)
	if err != nil {
		return 0, err
	}
	local, err := s.Sites.LocalHosts(ctx)
	if err != nil {
		return 0, err
	}
	due := make([]Link, 0, len(all))
	for _, l := range all {
		if s.rested(l) {
			due = append(due, l)
		}
	}
	var mu sync.Mutex
	done := 0
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(atOnce)
	for _, l := range due {
		g.Go(func() error {
			after := s.look(gctx, l, local)
			if err := gctx.Err(); err != nil {
				return err
			}
			// A link that was removed meanwhile needs no result.
			if err := s.Repo.SaveCheck(gctx, after); err != nil && fault.CodeOf(err) != "link.not_found" {
				return err
			}
			mu.Lock()
			defer mu.Unlock()
			done++
			progress(done, len(due))
			return nil
		})
	}
	err = g.Wait()
	if errors.Is(err, context.Canceled) {
		err = nil // stopped by the person; what is done is stored
	}
	return done, err
}

// look opens the source page and works out the new state.
func (s *Service) look(ctx context.Context, l Link, local []string) Link {
	page, err := s.Reader.Read(ctx, l.Source, local)
	now := s.Now()
	l.CheckedAt, l.Problem = &now, ""
	if err != nil {
		// The page did not let us in. That says nothing about the link, so the state stays.
		if l.Problem = fault.CodeOf(err); l.Problem == "" {
			l.Problem = "page.unreachable"
		}
		return l
	}
	anchor, follow, found := locate(page, l.Target)
	switch {
	case found:
		l.Anchor, l.Misses, l.LostAt, l.State = anchor, 0, nil, Nofollow
		if follow {
			l.State = Dofollow
		}
	default:
		l.Misses++
		if l.Misses >= missesUntilLost && l.State != Lost {
			l.State, l.LostAt = Lost, &now
		}
	}
	return l
}

// locate finds the best link to the target. A home page as target stands for every page of
// the website.
func locate(p Page, target string) (anchor string, follow, found bool) {
	want, err := url.Parse(target)
	if err != nil {
		return "", false, false
	}
	for _, a := range p.Anchors {
		u, err := url.Parse(a.URL)
		if err != nil || !leadsTo(u, want) {
			continue
		}
		follows := a.Follow && !p.Nofollow
		if !found || follows && !follow {
			anchor, follow, found = a.Text, follows, true
		}
	}
	return anchor, follow, found
}

func leadsTo(u, want *url.URL) bool {
	if bare(u.Hostname()) != bare(want.Hostname()) || u.Port() != want.Port() {
		return false
	}
	path := strings.TrimSuffix(want.Path, "/")
	if path == "" && want.RawQuery == "" {
		return true
	}
	if strings.TrimSuffix(u.Path, "/") != path {
		return false
	}
	// Extra parameters such as utm_source do not lead elsewhere, missing ones do.
	have := u.Query()
	for key, values := range want.Query() {
		if have.Get(key) != values[0] {
			return false
		}
	}
	return true
}
