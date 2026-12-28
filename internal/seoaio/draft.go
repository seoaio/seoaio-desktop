package seoaio

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"seoaio/desktop/internal/directory"
	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/guard"
	"seoaio/desktop/internal/markup"
	"seoaio/desktop/internal/post"
	"seoaio/desktop/internal/secret"
)

// The AI of SEOAIO writes a post of the person again for one place where a link is placed by
// hand: in its language and format, within its length and its rules. It costs credits, so the
// person first sees what goes to SEOAIO and its price, and then has it written.

const (
	draftSubject = "seoaio/draft"
	// waitRound is how long SEOAIO is asked to hold one answer, in seconds, and waitRounds how
	// many answers the app waits for. After that the person decides whether to wait again.
	waitRound  = 20
	waitRounds = 15
	// Limits of SEOAIO for one post.
	maxBody        = 30000
	maxPlaceName   = 120
	maxAddressSent = 500
	maxRules       = 1000
	maxTopics      = 12
	maxTopic       = 40
	maxTitle       = 300
	maxLinkText    = 200
	maxTags        = 20
	maxTag         = 60
	maxWish        = 500
	maxPlaceLength = 100000
	maxShort       = 500
	maxLong        = 5000
	maxCategory    = 120
)

// FromProfile is the post id of a text written from the profile of the website alone.
const FromProfile = ""

// DraftState says how far SEOAIO is with a post.
type DraftState string

// States of a draft.
const (
	Writing DraftState = "writing"
	Written DraftState = "done"
	Failed  DraftState = "failed"
)

// Place is where a post goes, as SEOAIO needs to know it to write for it.
type Place struct {
	Name      string   `json:"name"`
	URL       string   `json:"url"`
	Kind      string   `json:"kind"`
	Format    string   `json:"format"`
	Language  string   `json:"language"`
	Rules     string   `json:"rules"`
	Topics    []string `json:"topics"`
	MaxLength int      `json:"maxLength"`
}

// Material is the post as the person wrote it.
type Material struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	// Link is empty when the post has none: SEOAIO then links to the website.
	Link     string   `json:"link"`
	LinkText string   `json:"linkText"`
	Tags     []string `json:"tags"`
}

// About is what the profile of the website says, for a text written without a post.
type About struct {
	Short    string `json:"short"`
	Long     string `json:"long"`
	Category string `json:"category"`
}

// Order is exactly what goes to SEOAIO to have one post written for one place, and where:
// a post of the person, or else what the profile of the website says.
type Order struct {
	Server      string    `json:"server"`
	WorkspaceID string    `json:"workspaceId"`
	SiteID      string    `json:"siteId"`
	DirectoryID string    `json:"directoryId"`
	PostID      string    `json:"postId"`
	Place       Place     `json:"place"`
	Post        *Material `json:"post,omitempty"`
	About       *About    `json:"about,omitempty"`
	Instruction string    `json:"instruction"`
}

// Price is what SEOAIO expects a post to cost, and the most it can cost, in credits.
type Price struct {
	Expected int64 `json:"expected"`
	Hold     int64 `json:"hold"`
}

// DraftReview is an order with its price and the token for exactly it.
type DraftReview struct {
	Token string `json:"token"`
	Order Order  `json:"order"`
	Price Price  `json:"price"`
}

// Job is a task of SEOAIO as the app reads it.
type Job struct {
	ID      string
	Status  string // queued, running, succeeded, failed or canceled
	Credits int64
	// Problem is why the task failed, in the words of SEOAIO.
	Problem string
	// Result is set when the task succeeded.
	Result *Result
}

// Result is the post SEOAIO wrote.
type Result struct {
	Title      string
	Body       string
	Format     string
	Characters int
	MaxLength  int
}

// Draft is a post SEOAIO wrote for one place, kept on this computer.
type Draft struct {
	SiteID      string     `json:"siteId"`
	DirectoryID string     `json:"directoryId"`
	PostID      string     `json:"postId"`
	PostTitle   string     `json:"postTitle"`
	TaskID      string     `json:"taskId"`
	State       DraftState `json:"state" ts_type:"'writing' | 'done' | 'failed'"`
	Title       string     `json:"title"`
	Body        string     `json:"body"`
	Format      string     `json:"format" ts_type:"'plain' | 'markdown' | 'html'"`
	// Characters counts the body as the place counts it: the visible text of HTML.
	Characters int `json:"characters"`
	// MaxLength is what the place takes, 0 when unknown. The body may still be longer.
	MaxLength int   `json:"maxLength"`
	Credits   int64 `json:"credits"`
	// Tool is the AI tool on this computer that wrote the text; empty for the AI of SEOAIO and
	// for the person's own post.
	Tool string `json:"tool" ts_type:"'' | 'claude' | 'cursor' | 'antigravity'"`
	// Problem is why SEOAIO did not write the post, in its words.
	Problem   string    `json:"problem"`
	UpdatedAt time.Time `json:"updatedAt" ts_type:"string"`
}

// Places are where links are placed by hand: the directories of the app and of the person.
type Places interface {
	Find(ctx context.Context, id string) (directory.Directory, error)
}

// Posts are what the person wrote.
type Posts interface {
	Get(ctx context.Context, id string) (post.Post, error)
}

// Profiles are what the person says about each website, for the places that ask.
type Profiles interface {
	Profile(ctx context.Context, siteID string) (directory.Profile, error)
}

// ReviewDraft builds the order for one post and one place, asks SEOAIO its price and hands out
// a token for exactly it. SEOAIO reads the post to measure it; nothing is written or charged.
func (s *Service) ReviewDraft(ctx context.Context, language, directoryID, postID, instruction string) (DraftReview, error) {
	a, server, key, err := s.current(ctx, language)
	if err != nil {
		return DraftReview{}, err
	}
	o, err := s.order(ctx, a, server, directoryID, postID, instruction)
	if err != nil {
		return DraftReview{}, err
	}
	price, err := s.API.EstimateDraft(ctx, server, key, o)
	if err != nil {
		return DraftReview{}, s.signedOut(ctx, err)
	}
	token, err := s.Desk.Issue(draftSubject, o)
	return DraftReview{Token: token, Order: o, Price: price}, err
}

// WriteDraft has SEOAIO write the reviewed post, which costs credits, and waits for it. The
// draft is kept from the start: a post that takes longer than the wait, or than the app stays
// open, can be waited for again.
func (s *Service) WriteDraft(ctx context.Context, language, token, directoryID, postID, instruction string) (Draft, error) {
	a, server, key, err := s.current(ctx, language)
	if err != nil {
		return Draft{}, err
	}
	o, err := s.order(ctx, a, server, directoryID, postID, instruction)
	if err != nil {
		return Draft{}, err
	}
	earlier, err := s.draft(ctx, o.SiteID, o.DirectoryID, o.PostID)
	if err == nil && earlier.State == Writing {
		return Draft{}, fault.New("draft.writing") // the same post for the same place is not paid twice
	}
	if err != nil && fault.CodeOf(err) != "draft.not_found" {
		return Draft{}, err
	}
	ticket, err := s.Desk.Redeem(token, o)
	if err != nil {
		return Draft{}, err
	}
	job, err := s.API.WriteDraft(ctx, ticket, server, key, o)
	if err != nil {
		return Draft{}, s.signedOut(ctx, err)
	}
	d := Draft{
		SiteID: o.SiteID, DirectoryID: o.DirectoryID, PostID: o.PostID, TaskID: job.ID,
		State: Writing, Format: o.Place.Format, MaxLength: o.Place.MaxLength,
	}.with(job, s.Now())
	if o.Post != nil {
		d.PostTitle = o.Post.Title
	}
	if err := s.keepDraft(ctx, d); err != nil {
		return Draft{}, err
	}
	return s.wait(ctx, a, server, key, d)
}

// WaitDraft waits again for a post that SEOAIO is still writing. It only reads SEOAIO.
func (s *Service) WaitDraft(ctx context.Context, language, directoryID, postID string) (Draft, error) {
	a, server, key, err := s.current(ctx, language)
	if err != nil {
		return Draft{}, err
	}
	site, err := s.Site(ctx)
	if err != nil {
		return Draft{}, err
	}
	d, err := s.draft(ctx, site.ID, directoryID, postID)
	if err != nil || d.State != Writing {
		return d, err
	}
	return s.wait(ctx, a, server, key, d)
}

// Draft returns the text for one post and one place, for the website the app works for. It
// reads only this computer.
func (s *Service) Draft(ctx context.Context, directoryID, postID string) (Draft, error) {
	site, err := s.Site(ctx)
	if err != nil {
		return Draft{}, err
	}
	return s.draft(ctx, site.ID, directoryID, postID)
}

// maxEdit is the longest text the person may make of a draft.
const maxEdit = 100000

// EditDraft keeps the person's changes to a text that is ready. It reads only this computer.
func (s *Service) EditDraft(ctx context.Context, directoryID, postID, title, body string) (Draft, error) {
	d, err := s.Draft(ctx, directoryID, postID)
	if err != nil {
		return Draft{}, err
	}
	body = strings.TrimSpace(body)
	switch {
	case d.State != Written:
		return Draft{}, fault.New("draft.not_ready")
	case body == "":
		return Draft{}, fault.New("draft.empty")
	case utf8.RuneCountInString(body) > maxEdit:
		return Draft{}, fault.New("draft.too_long", strconv.Itoa(maxEdit))
	}
	d.Title, d.Body, d.Characters, d.UpdatedAt = clip(title, maxTitle), body, markup.Count(d.Format, body), s.Now()
	_, err = s.DB.ExecContext(ctx, `UPDATE draft SET title = ?, body = ?, characters = ?, updated_at = ?
		WHERE site_id = ? AND directory_id = ? AND post_id = ? AND state = 'done'`,
		d.Title, d.Body, d.Characters, d.UpdatedAt.UnixMilli(), d.SiteID, d.DirectoryID, d.PostID)
	if err != nil {
		return Draft{}, fmt.Errorf("save draft: %w", err)
	}
	return d, nil
}

// OwnDraft takes the person's own post as the text for one place, in its format, without the
// AI and without credits. A text that is being written or is ready stays: it may have cost
// credits.
func (s *Service) OwnDraft(ctx context.Context, directoryID, postID string) (Draft, error) {
	site, err := s.Site(ctx)
	if err != nil {
		return Draft{}, err
	}
	place, err := s.Places.Find(ctx, directoryID)
	if err != nil {
		return Draft{}, err
	}
	p, err := s.Posts.Get(ctx, postID)
	if err != nil {
		return Draft{}, err
	}
	if p.SiteID != site.ID {
		return Draft{}, fault.New("post.not_found") // a post of another website
	}
	earlier, err := s.draft(ctx, site.ID, place.ID, p.ID)
	switch {
	case err == nil && earlier.State != Failed:
		return Draft{}, fault.New("draft.exists")
	case err != nil && fault.CodeOf(err) != "draft.not_found":
		return Draft{}, err
	case strings.TrimSpace(p.Body) == "":
		return Draft{}, fault.New("draft.empty_post")
	}
	format := string(place.Format)
	body, err := markup.To(format, post.Text(p))
	if err != nil {
		return Draft{}, err
	}
	d := Draft{
		SiteID: site.ID, DirectoryID: place.ID, PostID: p.ID, PostTitle: p.Title, State: Written, Title: clip(p.Title, maxTitle),
		Body: body, Format: format, Characters: markup.Count(format, body), MaxLength: max(place.MaxLength, 0), UpdatedAt: s.Now(),
	}
	return d, s.keepDraft(ctx, d)
}

// Drafts lists the posts SEOAIO wrote for one place, for the website the app works for, the
// latest first. It reads only this computer.
func (s *Service) Drafts(ctx context.Context, directoryID string) ([]Draft, error) {
	site, err := s.Site(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, draftQuery+" WHERE d.site_id = ? AND d.directory_id = ? ORDER BY d.updated_at DESC", site.ID, directoryID)
	if err != nil {
		return nil, fmt.Errorf("list drafts: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []Draft{}
	for rows.Next() {
		d, err := scanDraft(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// wait asks SEOAIO about the task until it ends, a limited number of times. Each answer comes
// when the task ends or after waitRound seconds, so the app never asks again and again. When
// the app closes, the draft stays "writing" and can be waited for later.
func (s *Service) wait(ctx context.Context, a Account, server Server, key secret.Text, d Draft) (Draft, error) {
	for round := 0; round < waitRounds && d.State == Writing && ctx.Err() == nil; round++ {
		job, err := s.API.Job(ctx, server, key, a.WorkspaceID, d.TaskID, waitRound)
		if err != nil {
			return d, s.signedOut(ctx, err)
		}
		if d = d.with(job, s.Now()); d.State != Writing {
			return d, s.finishDraft(ctx, d)
		}
	}
	return d, nil
}

// with takes in what SEOAIO says about the task.
func (d Draft) with(j Job, now time.Time) Draft {
	d.Credits, d.UpdatedAt = j.Credits, now
	switch {
	case j.Status == "succeeded" && j.Result != nil:
		r := j.Result
		d.State, d.Title, d.Body, d.Format, d.Characters, d.MaxLength = Written, r.Title, r.Body, r.Format, r.Characters, r.MaxLength
	case j.Status == "failed" || j.Status == "canceled":
		d.State, d.Problem = Failed, j.Problem
	}
	return d
}

// order is what goes to SEOAIO, within its limits. The post must belong to the website the
// app works for; without a post, the profile of the website goes.
func (s *Service) order(ctx context.Context, a Account, server Server, directoryID, postID, instruction string) (Order, error) {
	site, err := s.Site(ctx)
	if err != nil {
		return Order{}, err
	}
	place, err := s.Places.Find(ctx, directoryID)
	if err != nil {
		return Order{}, err
	}
	o := Order{
		Server: server.URL, WorkspaceID: a.WorkspaceID, SiteID: site.ID, DirectoryID: place.ID, PostID: postID,
		Place: Place{
			Name: clip(place.Name, maxPlaceName), URL: place.URL, Kind: string(place.Kind), Format: string(place.Format), Language: place.Language,
			Rules: clip(place.Rules, maxRules), Topics: few(place.Topics, maxTopics, maxTopic), MaxLength: min(max(place.MaxLength, 0), maxPlaceLength),
		},
		Instruction: clip(instruction, maxWish),
	}
	if postID == FromProfile {
		p, err := s.Profiles.Profile(ctx, site.ID)
		if err != nil {
			return Order{}, err
		}
		o.About = &About{Short: clip(p.Short, maxShort), Long: clip(p.Long, maxLong), Category: clip(p.Category, maxCategory)}
		return o, nil
	}
	p, err := s.Posts.Get(ctx, postID)
	if err != nil {
		return Order{}, err
	}
	if p.SiteID != site.ID {
		return Order{}, fault.New("post.not_found") // a post of another website
	}
	body := strings.TrimSpace(p.Body)
	switch {
	case body == "":
		return Order{}, fault.New("draft.empty_post")
	case utf8.RuneCountInString(body) > maxBody:
		return Order{}, fault.New("draft.too_long", strconv.Itoa(maxBody))
	}
	o.Post = &Material{
		Title: clip(p.Title, maxTitle), Body: body, Link: address(p.Link), LinkText: clip(p.LinkText, maxLinkText), Tags: few(p.Tags, maxTags, maxTag),
	}
	return o, nil
}

// few keeps the first non-empty words of a list, each clipped.
func few(list []string, most, limit int) []string {
	out := []string{}
	for _, w := range list {
		if w = clip(w, limit); w != "" && len(out) < most {
			out = append(out, w)
		}
	}
	return out
}

// address is a link SEOAIO can use, or nothing: SEOAIO then links to the website.
func address(raw string) string {
	raw = strings.TrimSpace(raw)
	if u, err := guard.ParseURL(raw); err != nil || u.Host == "" || len(raw) > maxAddressSent {
		return ""
	}
	return raw
}

// A text written from the profile has no post, and so no post title.
const draftQuery = `SELECT d.site_id, d.directory_id, d.post_id, COALESCE(p.title, ''), d.task_id, d.state, d.title, d.body, d.format,
	d.characters, d.max_length, d.credits, d.tool, d.problem, d.updated_at FROM draft d LEFT JOIN post p ON p.id = d.post_id`

func scanDraft(row interface{ Scan(dest ...any) error }) (Draft, error) {
	var d Draft
	var at int64
	err := row.Scan(&d.SiteID, &d.DirectoryID, &d.PostID, &d.PostTitle, &d.TaskID, &d.State, &d.Title, &d.Body, &d.Format,
		&d.Characters, &d.MaxLength, &d.Credits, &d.Tool, &d.Problem, &at)
	if err != nil {
		return Draft{}, err
	}
	d.UpdatedAt = time.UnixMilli(at)
	return d, nil
}

func (s *Service) draft(ctx context.Context, siteID, directoryID, postID string) (Draft, error) {
	d, err := scanDraft(s.DB.QueryRowContext(ctx, draftQuery+" WHERE d.site_id = ? AND d.directory_id = ? AND d.post_id = ?", siteID, directoryID, postID))
	if errors.Is(err, sql.ErrNoRows) {
		return Draft{}, fault.New("draft.not_found")
	}
	if err != nil {
		return Draft{}, fmt.Errorf("read draft: %w", err)
	}
	return d, nil
}

// keepDraft stores a draft that SEOAIO started; it takes the place of an earlier one.
func (s *Service) keepDraft(ctx context.Context, d Draft) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO draft (site_id, directory_id, post_id, task_id, state, title, body, format, characters, max_length, credits, tool, problem, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (site_id, directory_id, post_id) DO UPDATE SET task_id = excluded.task_id, state = excluded.state, title = excluded.title,
		body = excluded.body, format = excluded.format, characters = excluded.characters, max_length = excluded.max_length,
		credits = excluded.credits, tool = excluded.tool, problem = excluded.problem, updated_at = excluded.updated_at`,
		d.SiteID, d.DirectoryID, d.PostID, d.TaskID, d.State, d.Title, d.Body, d.Format, d.Characters, d.MaxLength, d.Credits, d.Tool, d.Problem, d.UpdatedAt.UnixMilli())
	if err != nil {
		return fmt.Errorf("keep draft: %w", err)
	}
	return nil
}

// finishDraft stores the end of a task, unless a later task took the place of the draft.
func (s *Service) finishDraft(ctx context.Context, d Draft) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE draft SET state = ?, title = ?, body = ?, format = ?, characters = ?, max_length = ?, credits = ?, problem = ?, updated_at = ?
		WHERE site_id = ? AND directory_id = ? AND post_id = ? AND task_id = ?`,
		d.State, d.Title, d.Body, d.Format, d.Characters, d.MaxLength, d.Credits, d.Problem, d.UpdatedAt.UnixMilli(), d.SiteID, d.DirectoryID, d.PostID, d.TaskID)
	if err != nil {
		return fmt.Errorf("save draft: %w", err)
	}
	return nil
}
