package talk

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/store"
	"seoaio/desktop/internal/website"
)

// Service holds the usecases.
type Service struct{ Repo Repository }

const maxReply = 20_000

// Input is what the person fills in for a thread.
type Input struct {
	ID      string `json:"id"`
	URL     string `json:"url"`
	Title   string `json:"title"`
	Keyword string `json:"keyword"`
	State   State  `json:"state" ts_type:"'to_answer' | 'answered' | 'skipped'"`
	Reply   string `json:"reply"`
}

// List returns all threads: those to answer first, then the latest change first.
func (s *Service) List(ctx context.Context, siteID string) ([]Thread, error) {
	return s.Repo.List(ctx, siteID)
}

// Save adds or changes a thread. The page itself is not loaded.
func (s *Service) Save(ctx context.Context, siteID string, in Input) (Thread, error) {
	now := time.Now()
	t := Thread{ID: store.NewID(), SiteID: siteID, CreatedAt: now}
	if in.ID != "" {
		old, err := s.Repo.Get(ctx, in.ID)
		if err != nil {
			return Thread{}, err
		}
		if old.SiteID != siteID {
			return Thread{}, fault.New("talk.not_found") // a thread for another website
		}
		t = old
	}
	u, err := website.Address(in.URL)
	if err != nil {
		return Thread{}, err
	}
	t.URL, t.Title, t.Keyword, t.Reply, t.UpdatedAt = u.String(), strings.TrimSpace(in.Title), strings.TrimSpace(in.Keyword), strings.TrimSpace(in.Reply), now
	if t.Title == "" {
		t.Title = u.Hostname() + u.Path
	}
	if utf8.RuneCountInString(t.Reply) > maxReply {
		return Thread{}, fault.New("talk.reply_too_long", maxReply)
	}
	switch in.State {
	case ToAnswer, Answered, Skipped:
		t.State = in.State
	case "":
		t.State = ToAnswer
	default:
		return Thread{}, fault.New("talk.unknown_state")
	}
	return t, s.Repo.Save(ctx, t)
}

// Delete forgets a thread.
func (s *Service) Delete(ctx context.Context, id string) error { return s.Repo.Delete(ctx, id) }
