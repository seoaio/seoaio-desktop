package seoaio

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"seoaio/desktop/internal/assistant"
	"seoaio/desktop/internal/fault"
)

type fakeTools struct {
	got  []assistant.Task
	said []assistant.Chat
	err  error
	then func()
}

func (f *fakeTools) Write(_ context.Context, _ string, t assistant.Task) (assistant.Text, error) {
	f.got = append(f.got, t)
	if f.then != nil {
		f.then()
	}
	return assistant.Text{Title: "Từ công cụ", Body: "Nội dung mới", Tags: []string{"a"}}, f.err
}

func (f *fakeTools) Chat(_ context.Context, _ string, c assistant.Chat, show func(assistant.Writing)) (assistant.Answer, error) {
	f.said = append(f.said, c)
	show(assistant.Writing{Reply: "Đang"})
	return assistant.Answer{Reply: "Xong"}, f.err
}

// A tool on this computer writes for a place without SEOAIO and without credits.
func TestAToolWritesForAPlace(t *testing.T) {
	s, site := signedInFor(t)
	ctx, tools := t.Context(), &fakeTools{}
	s.Tools = tools
	d, err := s.ToolDraft(ctx, "cursor", "how-kteam", "p1", " Giọng thân mật ")
	require.NoError(t, err)
	require.Equal(t, []any{Written, "cursor", int64(0), "markdown", 12, 3000, "Pha V60 tại nhà"},
		[]any{d.State, d.Tool, d.Credits, d.Format, d.Characters, d.MaxLength, d.PostTitle})
	require.Empty(t, site.estimates)
	require.Empty(t, site.orders)
	task := tools.got[0]
	require.Equal(t, "Giọng thân mật", task.Wish)
	require.Equal(t, []any{"How Kteam", "vi", 600, 3000}, []any{task.Place.Name, task.Place.Language, task.Place.Length, task.Place.MaxLength})
	require.Equal(t, "https://doigio.vn/v60", task.Post.Link)

	kept, err := s.Draft(ctx, "how-kteam", "p1")
	require.NoError(t, err)
	require.Equal(t, []string{"cursor", "Nội dung mới"}, []string{kept.Tool, kept.Body})

	// A failure keeps the earlier text.
	tools.err = fault.New("assistant.failed", "Cursor", "limit")
	_, err = s.ToolDraft(ctx, "cursor", "how-kteam", "p1", "")
	require.Equal(t, "assistant.failed", fault.CodeOf(err))
	kept, err = s.Draft(ctx, "how-kteam", "p1")
	require.NoError(t, err)
	require.Equal(t, "Nội dung mới", kept.Body)
	tools.err = nil

	_, err = s.ToolDraft(ctx, "cursor", "how-kteam", "p2", "")
	require.Equal(t, "post.not_found", fault.CodeOf(err), "a post of another website")

	// From the profile alone, the link is the website.
	d, err = s.ToolDraft(ctx, "claude", "how-kteam", FromProfile, "")
	require.NoError(t, err)
	require.Equal(t, "claude", d.Tool)
	require.Contains(t, tools.got[len(tools.got)-1].Post.Link, "https://")
}

// What SEOAIO is writing costs credits: a tool does not take its place.
func TestAToolLeavesWhatSEOAIOWrites(t *testing.T) {
	s, _ := signedInFor(t)
	ctx, tools := t.Context(), &fakeTools{}
	s.Tools = tools
	writing := func() {
		require.NoError(t, s.keepDraft(ctx, Draft{SiteID: "s1", DirectoryID: "how-kteam", PostID: "p1", TaskID: "t9", State: Writing, Format: "markdown", UpdatedAt: s.Now()}))
	}
	tools.then = writing
	_, err := s.ToolDraft(ctx, "claude", "how-kteam", "p1", "")
	require.Equal(t, "draft.writing", fault.CodeOf(err))
	require.Len(t, tools.got, 1)
	_, err = s.ToolDraft(ctx, "claude", "how-kteam", "p1", "")
	require.Equal(t, "draft.writing", fault.CodeOf(err))
	require.Len(t, tools.got, 1, "not even started")
	kept, err := s.Draft(ctx, "how-kteam", "p1")
	require.NoError(t, err)
	require.Equal(t, "t9", kept.TaskID)
}

func TestAToolTalksAboutAPost(t *testing.T) {
	s, _ := signedInFor(t)
	tools := &fakeTools{}
	s.Tools = tools
	shown := ""
	a, err := s.ToolChat(t.Context(), "claude", assistant.Chat{Message: "Viết về V60"}, func(w assistant.Writing) { shown = w.Reply })
	require.NoError(t, err)
	require.Equal(t, []string{"Xong", "Đang"}, []string{a.Reply, shown})
	require.NotEmpty(t, tools.said[0].Site.Name)
	require.Empty(t, tools.said[0].House)
}

// The writing rules of a website reach every tool, and no other website.
func TestWritingRulesOfAWebsite(t *testing.T) {
	s, _ := signedInFor(t)
	ctx, tools := t.Context(), &fakeTools{}
	s.Tools = tools
	require.NoError(t, s.SaveWritingRules(ctx, "  Xưng mình, gọi bạn  "))
	require.Equal(t, "assistant.rules_too_long", fault.CodeOf(s.SaveWritingRules(ctx, strings.Repeat("ă", maxHouse+1))))
	rules, err := s.WritingRules(ctx)
	require.NoError(t, err)
	require.Equal(t, "Xưng mình, gọi bạn", rules)
	_, err = s.ToolChat(ctx, "claude", assistant.Chat{Message: "x"}, func(assistant.Writing) {})
	require.NoError(t, err)
	_, err = s.ToolDraft(ctx, "claude", "how-kteam", FromProfile, "")
	require.NoError(t, err)
	require.Equal(t, []string{rules, rules}, []string{tools.said[0].House, tools.got[0].House})
	var kept string
	require.NoError(t, s.DB.QueryRow("SELECT value FROM setting WHERE key = 'writing_rules:s1'").Scan(&kept))
	require.Equal(t, rules, kept)
}
