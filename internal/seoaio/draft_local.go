package seoaio

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"seoaio/desktop/internal/assistant"
	"seoaio/desktop/internal/directory"
	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/markup"
)

// Tools are the AI tools of the person on this computer.
type Tools interface {
	Chat(ctx context.Context, id string, c assistant.Chat, show func(assistant.Writing)) (assistant.Answer, error)
	Write(ctx context.Context, id string, t assistant.Task) (assistant.Text, error)
}

// ToolDraft has an AI tool on this computer write for one place, from the same material that
// SEOAIO would get. SEOAIO takes no part in it, so it costs no credits. An earlier text stays
// until the new one is there.
func (s *Service) ToolDraft(ctx context.Context, tool, directoryID, postID, instruction string) (Draft, error) {
	site, err := s.Site(ctx)
	if err != nil {
		return Draft{}, err
	}
	if err := s.notWriting(ctx, site.ID, directoryID, postID); err != nil {
		return Draft{}, err
	}
	o, err := s.order(ctx, Account{}, Server{}, directoryID, postID, instruction)
	if err != nil {
		return Draft{}, err
	}
	about, err := s.about(ctx, site)
	if err != nil {
		return Draft{}, err
	}
	p := o.Place
	house, err := s.WritingRules(ctx)
	if err != nil {
		return Draft{}, err
	}
	task := assistant.Task{Site: about, Wish: o.Instruction, House: house, Place: assistant.Place{
		Name: p.Name, URL: p.URL, Kind: p.Kind, Format: p.Format, Language: p.Language, Rules: p.Rules, Topics: p.Topics,
		Length: usualLength(o), MaxLength: p.MaxLength,
	}}
	if o.Post != nil {
		task.Post = assistant.Post{Title: o.Post.Title, Body: o.Post.Body, Link: o.Post.Link, LinkText: o.Post.LinkText, Tags: o.Post.Tags}
	}
	if task.Post.Link == "" {
		task.Post.Link = about.URL
	}
	text, err := s.Tools.Write(ctx, tool, task)
	if err != nil {
		return Draft{}, err
	}
	// The person can have asked SEOAIO in the meantime: what costs credits is not lost.
	if err := s.notWriting(ctx, site.ID, directoryID, postID); err != nil {
		return Draft{}, err
	}
	d := Draft{
		SiteID: site.ID, DirectoryID: directoryID, PostID: postID, State: Written, Tool: tool, Title: clip(text.Title, maxTitle), Body: text.Body,
		Format: p.Format, Characters: markup.Count(p.Format, text.Body), MaxLength: p.MaxLength, UpdatedAt: s.Now(),
	}
	if o.Post != nil {
		d.PostTitle = o.Post.Title
	}
	return d, s.keepDraft(ctx, d)
}

// ToolChat has an AI tool on this computer answer one message about a post in the editor.
// Nothing is kept: what changes goes into the form, where the person edits and saves it.
func (s *Service) ToolChat(ctx context.Context, tool string, c assistant.Chat, show func(assistant.Writing)) (assistant.Answer, error) {
	site, err := s.Site(ctx)
	if err != nil {
		return assistant.Answer{}, err
	}
	if c.Site, err = s.about(ctx, site); err != nil {
		return assistant.Answer{}, err
	}
	if c.House, err = s.WritingRules(ctx); err != nil {
		return assistant.Answer{}, err
	}
	return s.Tools.Chat(ctx, tool, c, show)
}

// maxHouse is how long the writing rules of a website can be, in characters.
const maxHouse = 3000

// WritingRules are what the person wants in every text the tools write for the chosen website.
func (s *Service) WritingRules(ctx context.Context) (string, error) {
	site, err := s.Site(ctx)
	if err != nil {
		return "", err
	}
	var rules string
	err = s.DB.QueryRowContext(ctx, "SELECT value FROM setting WHERE key = ?", houseKey(site.ID)).Scan(&rules)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("read writing rules: %w", err)
	}
	return rules, nil
}

// SaveWritingRules keeps the writing rules of the chosen website on this computer.
func (s *Service) SaveWritingRules(ctx context.Context, rules string) error {
	site, err := s.Site(ctx)
	if err != nil {
		return err
	}
	rules = strings.TrimSpace(rules)
	if utf8.RuneCountInString(rules) > maxHouse {
		return fault.New("assistant.rules_too_long", strconv.Itoa(maxHouse))
	}
	_, err = s.DB.ExecContext(ctx, "INSERT INTO setting (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value", houseKey(site.ID), rules)
	if err != nil {
		return fmt.Errorf("save writing rules: %w", err)
	}
	return nil
}

func houseKey(siteID string) string { return "writing_rules:" + siteID }

func (s *Service) notWriting(ctx context.Context, siteID, directoryID, postID string) error {
	earlier, err := s.draft(ctx, siteID, directoryID, postID)
	switch {
	case err == nil && earlier.State == Writing:
		return fault.New("draft.writing")
	case err != nil && fault.CodeOf(err) != "draft.not_found":
		return err
	}
	return nil
}

func (s *Service) about(ctx context.Context, site Site) (assistant.Site, error) {
	p, err := s.Profiles.Profile(ctx, site.ID)
	if err != nil {
		return assistant.Site{}, err
	}
	address := site.URL
	if address == "" {
		address = "https://" + site.Domain
	}
	return assistant.Site{
		Name: site.Name, URL: address, Short: clip(p.Short, maxShort), Long: clip(p.Long, maxLong), Category: clip(p.Category, maxCategory),
	}, nil
}

// shortestBody is what a text for a place has at least, in characters.
const shortestBody = 600

// usualLength is how long a text for a place is: the length of the post, as the kind of place
// suits, or less when only the profile speaks. It is as SEOAIO writes it, except that a blog gets
// a full article also from the profile: a tool on this computer does not charge by the character.
func usualLength(o Order) int {
	fromPost, fromProfile := 3000, 1500
	switch directory.Kind(o.Place.Kind) {
	case directory.KindDirectory:
		fromPost, fromProfile = 1500, 1200
	case directory.KindLaunch:
		fromPost = 2000
	case directory.KindQA:
		fromPost = 2500
	case directory.KindBlog:
		fromPost, fromProfile = 12000, 8000
	}
	n := fromProfile
	if o.Post != nil {
		n = min(max(utf8.RuneCountInString(o.Post.Body), shortestBody), fromPost)
	}
	if o.Place.MaxLength > 0 {
		n = min(n, o.Place.MaxLength)
	}
	return n
}
