package post

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/store"
	"seoaio/desktop/internal/website"
	"seoaio/desktop/internal/wordpress"
)

// Service holds the usecases.
type Service struct {
	Repo     Repository
	Websites Websites
	Blog     Blog
	Desk     Desk
}

const maxTags = 20

// List returns the posts for one website on SEOAIO, the latest change first.
func (s *Service) List(ctx context.Context, siteID string) ([]Post, error) {
	return s.Repo.List(ctx, siteID)
}

// Get returns one post.
func (s *Service) Get(ctx context.Context, id string) (Post, error) { return s.Repo.Get(ctx, id) }

// Save stores a post for one website on SEOAIO on this computer. Nothing is sent.
func (s *Service) Save(ctx context.Context, siteID string, in Input) (Post, error) {
	now := time.Now()
	p := Post{ID: store.NewID(), SiteID: siteID, CreatedAt: now}
	if in.ID != "" {
		old, err := s.Repo.Get(ctx, in.ID)
		if err != nil {
			return Post{}, err
		}
		if old.SiteID != siteID {
			return Post{}, fault.New("post.not_found") // a post for another website
		}
		p = old
	}
	p.Title, p.Body, p.LinkText, p.UpdatedAt = strings.TrimSpace(in.Title), strings.TrimSpace(in.Body), strings.TrimSpace(in.LinkText), now
	if p.Title == "" {
		return Post{}, fault.New("post.needs_title")
	}
	if p.Link = strings.TrimSpace(in.Link); p.Link != "" {
		u, err := website.Address(p.Link)
		if err != nil {
			return Post{}, err
		}
		p.Link = u.String()
	}
	p.Tags = []string{}
	for _, t := range in.Tags {
		t = strings.Join(strings.Fields(t), " ")
		if t != "" && !slices.ContainsFunc(p.Tags, func(o string) bool { return strings.EqualFold(o, t) }) {
			p.Tags = append(p.Tags, t)
		}
	}
	if len(p.Tags) > maxTags {
		return Post{}, fault.New("post.too_many_tags", maxTags)
	}
	versions := make([]Version, 0, len(in.Versions))
	for _, vi := range in.Versions {
		v := Version{WebsiteID: vi.WebsiteID, State: Open}
		if i := slices.IndexFunc(p.Versions, func(o Version) bool { return o.WebsiteID == vi.WebsiteID }); i >= 0 {
			v = p.Versions[i]
		}
		v.Intro = strings.TrimSpace(vi.Intro)
		versions = append(versions, v)
	}
	// What is on a website stays on record, or the next review could not warn about a second
	// post there.
	for _, v := range p.Versions {
		if v.State != Open && !slices.ContainsFunc(versions, func(o Version) bool { return o.WebsiteID == v.WebsiteID }) {
			versions = append(versions, v)
		}
	}
	p.Versions = versions
	if err := s.Repo.Save(ctx, p); err != nil {
		return Post{}, err
	}
	return p, nil
}

// Delete forgets a post here. Copies on websites stay.
func (s *Service) Delete(ctx context.Context, id string) error { return s.Repo.Delete(ctx, id) }

// Prepare writes the post out for each chosen website and warns about twins.
func (s *Service) Prepare(ctx context.Context, id string) (Prepared, error) {
	p, err := s.Repo.Get(ctx, id)
	if err != nil {
		return Prepared{}, err
	}
	out := Prepared{Copies: make([]Copy, 0, len(p.Versions)), Twins: twins(p)}
	for _, v := range p.Versions {
		text := compose(p, v.Intro)
		html, err := toHTML(text)
		if err != nil {
			return Prepared{}, err
		}
		out.Copies = append(out.Copies, Copy{WebsiteID: v.WebsiteID, Title: p.Title, Text: text, HTML: html, Link: p.Link, Tags: strings.Join(p.Tags, ", ")})
	}
	return out, nil
}

// draft is everything Review and Send have to agree on.
type draft struct {
	post       Post
	version    Version
	site       website.Website
	access     website.Access
	account    website.Account
	submission wordpress.Submission
}

func (s *Service) draft(ctx context.Context, postID, websiteID string, status wordpress.Status) (draft, error) {
	if status != wordpress.Draft && status != wordpress.Publish {
		return draft{}, fault.New("post.unknown_status")
	}
	p, err := s.Repo.Get(ctx, postID)
	if err != nil {
		return draft{}, err
	}
	i := slices.IndexFunc(p.Versions, func(v Version) bool { return v.WebsiteID == websiteID })
	if i < 0 {
		return draft{}, fault.New("post.website_not_chosen")
	}
	html, err := toHTML(compose(p, p.Versions[i].Intro))
	if err != nil {
		return draft{}, err
	}
	if html == "" {
		return draft{}, fault.New("post.empty")
	}
	w, access, err := s.Websites.Access(ctx, websiteID)
	if err != nil {
		return draft{}, err
	}
	me, err := s.Blog.WhoAmI(ctx, access)
	if err != nil {
		return draft{}, err
	}
	if status == wordpress.Publish && !me.CanPublish {
		return draft{}, fault.New("post.cannot_publish", me.Name)
	}
	tags, err := s.Blog.FindTags(ctx, access, p.Tags)
	if err != nil {
		return draft{}, err
	}
	return draft{post: p, version: p.Versions[i], site: w, access: access, account: me, submission: wordpress.Submission{
		PostURL: wordpress.PostURL(w.URL), TagURL: wordpress.TagURL(w.URL), Username: w.Username,
		Title: p.Title, HTML: html, Status: status, Tags: tags,
	}}, nil
}

// Review shows what would be sent to one website and hands out the token to do it. It only
// reads from the website.
func (s *Service) Review(ctx context.Context, postID, websiteID string, status wordpress.Status) (Review, error) {
	d, err := s.draft(ctx, postID, websiteID, status)
	if err != nil {
		return Review{}, err
	}
	token, err := s.Desk.Issue(postID+"/"+websiteID, d.submission)
	if err != nil {
		return Review{}, err
	}
	mine := []Twin{}
	for _, t := range twins(d.post) {
		if t.WebsiteA == websiteID || t.WebsiteB == websiteID {
			mine = append(mine, t)
		}
	}
	return Review{Token: token, WebsiteName: d.site.Name, Account: d.account.Name, Submission: d.submission, Before: d.version, Twins: mine}, nil
}

// Send creates the post on one website. The token must come from a Review of the same
// content; everything is put together again and compared, so an edit in between stops it.
func (s *Service) Send(ctx context.Context, token, postID, websiteID string, status wordpress.Status) (Version, error) {
	if token == "" {
		return Version{}, fault.New("confirm.missing")
	}
	d, err := s.draft(ctx, postID, websiteID, status)
	if err != nil {
		return Version{}, err
	}
	ticket, err := s.Desk.Redeem(token, d.submission)
	if err != nil {
		return Version{}, err
	}
	// Written down before sending: if the app dies halfway, the person still learns that
	// there may be a post.
	before, now := d.version, time.Now()
	v := before
	v.State, v.SentAs, v.SentAt = Unsure, string(status), &now
	if err := s.Repo.SaveOutcome(ctx, postID, v); err != nil {
		return Version{}, err
	}
	result, err := s.Blog.Send(ctx, ticket, d.access, d.submission)
	// The outcome is stored even when the window was closed meanwhile.
	ctx = context.WithoutCancel(ctx)
	if err != nil {
		if errors.Is(err, wordpress.ErrUnsure) {
			return Version{}, err
		}
		return Version{}, errors.Join(err, s.Repo.SaveOutcome(ctx, postID, before))
	}
	v.State, v.RemoteURL = Sent, result.URL
	if result.Status != "" {
		v.SentAs = result.Status
	}
	return v, s.Repo.SaveOutcome(ctx, postID, v)
}

// MarkPlaced notes that the person posted a version by hand. An empty address undoes it.
func (s *Service) MarkPlaced(ctx context.Context, postID, websiteID, address string) (Version, error) {
	p, err := s.Repo.Get(ctx, postID)
	if err != nil {
		return Version{}, err
	}
	i := slices.IndexFunc(p.Versions, func(v Version) bool { return v.WebsiteID == websiteID })
	if i < 0 {
		return Version{}, fault.New("post.website_not_chosen")
	}
	v := p.Versions[i]
	v.State, v.RemoteURL, v.SentAs, v.SentAt = Open, "", "", nil
	if strings.TrimSpace(address) != "" {
		u, err := website.Address(address)
		if err != nil {
			return Version{}, err
		}
		now := time.Now()
		v.State, v.RemoteURL, v.SentAt = Placed, u.String(), &now
	}
	return v, s.Repo.SaveOutcome(ctx, postID, v)
}
