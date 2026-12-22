package directory

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/store"
	"seoaio/desktop/internal/website"
)

// Categories that directories are sorted into.
var Categories = []string{"startup", "software", "ai", "open_source", "local", "b2b", "registry", "reviews", "design", "blog", "general", "classifieds", "industry"}

// Service holds the usecases.
type Service struct{ Repo Repository }

const maxNote = 2000

// List returns all directories with the marks of one website. Without a website all marks
// are "to do".
func (s *Service) List(ctx context.Context, websiteID string) ([]Entry, error) {
	list, err := Builtin()
	if err != nil {
		return nil, err
	}
	own, err := s.Repo.List(ctx)
	if err != nil {
		return nil, err
	}
	marks := map[string]Mark{}
	if websiteID != "" {
		if marks, err = s.Repo.Marks(ctx, websiteID); err != nil {
			return nil, err
		}
	}
	out := make([]Entry, 0, len(own)+len(list))
	for _, d := range slices.Concat(own, list) {
		m, ok := marks[d.ID]
		if !ok {
			m = Mark{State: ToDo}
		}
		out = append(out, Entry{Directory: d, Mark: m})
	}
	return out, nil
}

var (
	country  = regexp.MustCompile(`^([A-Z]{2}|INT)$`)
	langCode = regexp.MustCompile(`^[a-z]{2}$`)
)

func check(in Input) (Directory, error) {
	d := Directory{ID: in.ID, Name: strings.TrimSpace(in.Name), Category: strings.TrimSpace(in.Category), Country: strings.ToUpper(strings.TrimSpace(in.Country)),
		Language: strings.ToLower(strings.TrimSpace(in.Language)), Price: in.Price, Note: strings.TrimSpace(in.Note), Own: true}
	u, err := website.Address(in.URL)
	if err != nil {
		return Directory{}, err
	}
	d.URL = u.String()
	if d.Name == "" {
		d.Name = u.Hostname()
	}
	if d.Category == "" {
		d.Category = "general"
	}
	if d.Country == "" {
		d.Country = International
	}
	if d.Language == "" {
		d.Language = "en"
	}
	if d.Price == "" {
		d.Price = Unknown
	}
	switch {
	case !slices.Contains(Categories, d.Category):
		return Directory{}, fault.New("directory.unknown_category", d.Category)
	case !country.MatchString(d.Country):
		return Directory{}, fault.New("directory.unknown_country", d.Country)
	case !langCode.MatchString(d.Language):
		return Directory{}, fault.New("directory.unknown_language", d.Language)
	case !slices.Contains([]Price{Free, Paid, Both, Unknown}, d.Price):
		return Directory{}, fault.New("directory.unknown_price", string(d.Price))
	case utf8.RuneCountInString(d.Note) > maxNote:
		return Directory{}, fault.New("directory.note_too_long", maxNote)
	}
	return d, nil
}

// Save adds or changes a directory of the person's own.
func (s *Service) Save(ctx context.Context, in Input) (Directory, error) {
	d, err := check(in)
	if err != nil {
		return Directory{}, err
	}
	if d.ID == "" {
		d.ID = store.NewID()
	} else if _, err := s.Repo.Get(ctx, d.ID); err != nil {
		return Directory{}, err // built-in entries are not in the repository and stay as they are
	}
	return d, s.Repo.Save(ctx, d)
}

// Delete removes a directory of the person's own with all its marks.
func (s *Service) Delete(ctx context.Context, id string) error { return s.Repo.Delete(ctx, id) }

// SaveMark notes how far the person is with one website in one directory.
func (s *Service) SaveMark(ctx context.Context, websiteID, directoryID string, m Mark) error {
	m.Note = strings.TrimSpace(m.Note)
	switch m.State {
	case ToDo, Sent, Approved, Rejected:
	default:
		return fault.New("directory.unknown_state")
	}
	if m.Day != "" {
		if _, err := time.Parse(time.DateOnly, m.Day); err != nil {
			return fault.New("directory.bad_day").WithCause(err)
		}
	}
	if utf8.RuneCountInString(m.Note) > maxNote {
		return fault.New("directory.note_too_long", maxNote)
	}
	list, err := Builtin()
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(list, func(d Directory) bool { return d.ID == directoryID }) {
		if _, err := s.Repo.Get(ctx, directoryID); err != nil {
			return err
		}
	}
	return s.Repo.SaveMark(ctx, websiteID, directoryID, m)
}
