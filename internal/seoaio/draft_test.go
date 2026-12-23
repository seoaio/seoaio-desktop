package seoaio

import (
	"context"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"seoaio/desktop/internal/directory"
	"seoaio/desktop/internal/fault"
)

const (
	running   = `{"id":"t1","kind":"placement.write","status":"running","progress":40,"step":"write","credits":0}`
	succeeded = `{"id":"t1","kind":"placement.write","status":"succeeded","progress":100,"step":"","credits":512,
		"result":{"title":"Pha V60 tại nhà","body":"Tỉ lệ 1:15 là đủ.\n\n[hướng dẫn](https://doigio.vn/v60)","format":"markdown","characters":48,"maxLength":3000}}`
	failed = `{"id":"t1","kind":"placement.write","status":"failed","progress":80,"step":"write","credits":0,"errorCode":"ai.failed","errorMessage":"AI đang quá tải."}`
)

// signedInFor s1 is the app of the tests, working for the website s1, with a post for s1 and
// one for s2.
func signedInFor(t *testing.T) (*Service, *website) {
	t.Helper()
	site := newWebsite(t)
	s, _ := newService(t, links())
	_, err := s.SignIn(t.Context(), site.URL, true, "vi", site.agree(t, url.Values{"code": {"code-1"}}))
	require.NoError(t, err)
	_, err = s.Overview(t.Context(), "vi")
	require.NoError(t, err)
	_, err = s.ChooseSite(t.Context(), "s1")
	require.NoError(t, err)
	_, err = s.DB.Exec(`INSERT INTO post (id, site_id, title, body, link, link_text, tags, created_at, updated_at) VALUES
		('p1', 's1', 'Pha V60 tại nhà', '  Một công thức dễ nhớ là 15 g cà phê cho 250 g nước.  ', 'https://doigio.vn/v60', 'hướng dẫn', '["cà phê","","V60"]', 1, 1),
		('p2', 's2', 'Bài của website khác', 'Nội dung.', '', '', '[]', 1, 1),
		('p3', 's1', 'Trống', '   ', 'không phải địa chỉ', '', '[]', 1, 1)`)
	require.NoError(t, err)
	return s, site
}

func (w *website) answerTask(answer func(n int) string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.task, w.asks = answer, nil
}

func TestAPostIsWrittenOnlyAfterItsPriceWasShown(t *testing.T) {
	s, site := signedInFor(t)
	ctx := t.Context()

	review, err := s.ReviewDraft(ctx, "vi", "how-kteam", "p1", " Giọng thân mật ")
	require.NoError(t, err)
	require.Equal(t, Price{Expected: 617, Hold: 3300}, review.Price)
	o := review.Order
	require.Equal(t, Place{Name: "How Kteam", URL: "https://howkteam.vn/", Kind: "qa", Format: "markdown", Language: "vi", Rules: o.Place.Rules, Topics: o.Place.Topics, MaxLength: 3000}, o.Place)
	require.Equal(t, &Material{Title: "Pha V60 tại nhà", Body: "Một công thức dễ nhớ là 15 g cà phê cho 250 g nước.", Link: "https://doigio.vn/v60", LinkText: "hướng dẫn", Tags: []string{"cà phê", "V60"}}, o.Post)
	require.Equal(t, "Giọng thân mật", o.Instruction)
	require.Equal(t, []string{site.URL, "ws1", "s1", "how-kteam", "p1"}, []string{o.Server, o.WorkspaceID, o.SiteID, o.DirectoryID, o.PostID})
	// SEOAIO reads only the place, the post and the wish.
	require.Len(t, site.estimates, 1)
	require.Equal(t, []string{"instruction", "place", "post"}, keys(site.estimates[0]))
	require.Empty(t, site.orders, "a price writes nothing")

	_, err = s.WriteDraft(ctx, "vi", "made-up", "how-kteam", "p1", "Giọng thân mật")
	require.Equal(t, "confirm.missing", fault.CodeOf(err))
	review, err = s.ReviewDraft(ctx, "vi", "how-kteam", "p1", "Giọng thân mật")
	require.NoError(t, err)
	_, err = s.WriteDraft(ctx, "vi", review.Token, "how-kteam", "p1", "Giọng vui vẻ")
	require.Equal(t, "confirm.changed", fault.CodeOf(err), "the wish is part of what was priced")
	require.Empty(t, site.orders)

	// SEOAIO is asked until the task ends, each time holding its answer.
	site.answerTask(func(n int) string {
		if n < 2 {
			return running
		}
		return succeeded
	})
	review, err = s.ReviewDraft(ctx, "vi", "how-kteam", "p1", "Giọng thân mật")
	require.NoError(t, err)
	d, err := s.WriteDraft(ctx, "vi", review.Token, "how-kteam", "p1", "Giọng thân mật")
	require.NoError(t, err)
	require.Len(t, site.orders, 1)
	require.Equal(t, []string{"wait=20", "wait=20"}, site.asks)
	require.Equal(t, Written, d.State)
	require.Equal(t, "Pha V60 tại nhà", d.Title)
	require.Contains(t, d.Body, "[hướng dẫn](https://doigio.vn/v60)")
	require.Equal(t, []any{"markdown", 48, 3000, int64(512), "t1"}, []any{d.Format, d.Characters, d.MaxLength, d.Credits, d.TaskID})
	_, err = s.WriteDraft(ctx, "vi", review.Token, "how-kteam", "p1", "Giọng thân mật")
	require.Equal(t, "confirm.missing", fault.CodeOf(err), "a token is good once")
	require.Len(t, site.orders, 1)

	// The post stays on this computer.
	kept, err := s.Drafts(ctx, "how-kteam")
	require.NoError(t, err)
	require.Len(t, kept, 1)
	require.Equal(t, "Pha V60 tại nhà", kept[0].PostTitle)
	require.Equal(t, d.Body, kept[0].Body)
	other, err := s.Drafts(ctx, "tinh-te")
	require.NoError(t, err)
	require.Empty(t, other)

	// A failure is kept with the words of SEOAIO, and takes the place of the earlier post.
	site.answerTask(func(int) string { return failed })
	review, err = s.ReviewDraft(ctx, "vi", "how-kteam", "p1", "")
	require.NoError(t, err)
	d, err = s.WriteDraft(ctx, "vi", review.Token, "how-kteam", "p1", "")
	require.NoError(t, err)
	require.Equal(t, Failed, d.State)
	require.Equal(t, "AI đang quá tải.", d.Problem)
	kept, err = s.Drafts(ctx, "how-kteam")
	require.NoError(t, err)
	require.Equal(t, Failed, kept[0].State)
}

func TestAPostThatTakesLongCanBeWaitedForAgain(t *testing.T) {
	s, site := signedInFor(t)
	ctx := t.Context()
	site.answerTask(func(int) string { return running })
	review, err := s.ReviewDraft(ctx, "vi", "how-kteam", "p1", "")
	require.NoError(t, err)
	d, err := s.WriteDraft(ctx, "vi", review.Token, "how-kteam", "p1", "")
	require.NoError(t, err)
	require.Equal(t, Writing, d.State)
	require.Len(t, site.asks, waitRounds, "the app asks a limited number of times")

	// The same post for the same place is not paid twice while SEOAIO writes it.
	review, err = s.ReviewDraft(ctx, "vi", "how-kteam", "p1", "")
	require.NoError(t, err)
	_, err = s.WriteDraft(ctx, "vi", review.Token, "how-kteam", "p1", "")
	require.Equal(t, "draft.writing", fault.CodeOf(err))
	require.Len(t, site.orders, 1)

	site.answerTask(func(int) string { return succeeded })
	d, err = s.WaitDraft(ctx, "vi", "how-kteam", "p1")
	require.NoError(t, err)
	require.Equal(t, Written, d.State)
	require.Len(t, site.asks, 1)
	_, err = s.WaitDraft(ctx, "vi", "how-kteam", "p3")
	require.Equal(t, "draft.not_found", fault.CodeOf(err))
}

func TestOnlyAPostOfTheWebsiteWithTextGoes(t *testing.T) {
	s, site := signedInFor(t)
	ctx := t.Context()
	_, err := s.ReviewDraft(ctx, "vi", "how-kteam", "p2", "")
	require.Equal(t, "post.not_found", fault.CodeOf(err), "a post of another website")
	_, err = s.ReviewDraft(ctx, "vi", "how-kteam", "p3", "")
	require.Equal(t, "draft.empty_post", fault.CodeOf(err))
	_, err = s.ReviewDraft(ctx, "vi", "no-such-place", "p1", "")
	require.Equal(t, "directory.not_found", fault.CodeOf(err))
	_, err = s.DB.Exec("UPDATE post SET body = ? WHERE id = 'p1'", strings.Repeat("a", maxBody+1))
	require.NoError(t, err)
	_, err = s.ReviewDraft(ctx, "vi", "how-kteam", "p1", "")
	require.Equal(t, "draft.too_long", fault.CodeOf(err))
	_, err = s.DB.Exec("UPDATE post SET body = 'Ngắn.', link = 'không phải địa chỉ' WHERE id = 'p1'")
	require.NoError(t, err)
	review, err := s.ReviewDraft(ctx, "vi", "how-kteam", "p1", strings.Repeat("ý", 600))
	require.NoError(t, err)
	require.Empty(t, review.Order.Post.Link, "SEOAIO then links to the website")
	require.Len(t, []rune(review.Order.Instruction), maxWish)
	require.NotContains(t, site.estimates[0]["post"], "link", "an empty link is left out")
}

func keys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func TestThePersonsOwnPostAndEditsStayOnThisComputer(t *testing.T) {
	s, site := signedInFor(t)
	ctx := t.Context()
	const own = "Một công thức dễ nhớ là 15 g cà phê cho 250 g nước.\n\n[hướng dẫn](<https://doigio.vn/v60>)"

	// The post itself, in the format of each place, without the AI and without credits.
	h, err := s.OwnDraft(ctx, "tinh-te", "p1")
	require.NoError(t, err)
	require.Equal(t, []any{Written, "html", "Pha V60 tại nhà", "", int64(0)}, []any{h.State, h.Format, h.Title, h.TaskID, h.Credits})
	require.Contains(t, h.Body, `<a href="https://doigio.vn/v60">hướng dẫn</a>`)
	require.Less(t, h.Characters, len([]rune(h.Body)), "a place counts the text it shows")
	m, err := s.OwnDraft(ctx, "how-kteam", "p1")
	require.NoError(t, err)
	require.Equal(t, own, m.Body)
	require.Equal(t, []int{len([]rune(own)), 3000}, []int{m.Characters, m.MaxLength})
	require.Empty(t, site.estimates, "nothing goes to SEOAIO")
	require.Empty(t, site.orders)

	_, err = s.OwnDraft(ctx, "how-kteam", "p1")
	require.Equal(t, "draft.exists", fault.CodeOf(err), "a text that is there stays: it may have cost credits")
	_, err = s.OwnDraft(ctx, "how-kteam", "p2")
	require.Equal(t, "post.not_found", fault.CodeOf(err), "a post of another website")
	_, err = s.OwnDraft(ctx, "how-kteam", "p3")
	require.Equal(t, "draft.empty_post", fault.CodeOf(err))

	// The person edits the text before it goes anywhere.
	e, err := s.EditDraft(ctx, "how-kteam", "p1", "  Pha V60 cho người mới  ", "  Nội dung **mới**.  ")
	require.NoError(t, err)
	require.Equal(t, []any{"Pha V60 cho người mới", "Nội dung **mới**.", 17}, []any{e.Title, e.Body, e.Characters})
	kept, err := s.Draft(ctx, "how-kteam", "p1")
	require.NoError(t, err)
	require.Equal(t, []string{e.Title, e.Body}, []string{kept.Title, kept.Body})
	_, err = s.EditDraft(ctx, "how-kteam", "p1", "", "  ")
	require.Equal(t, "draft.empty", fault.CodeOf(err))
	_, err = s.EditDraft(ctx, "how-kteam", "p1", "", strings.Repeat("ạ", maxEdit+1))
	require.Equal(t, "draft.too_long", fault.CodeOf(err))
	_, err = s.EditDraft(ctx, "how-kteam", "p3", "", "Nội dung.")
	require.Equal(t, "draft.not_found", fault.CodeOf(err))

	// A failed text cannot be edited, but the post itself can take its place.
	site.answerTask(func(int) string { return failed })
	review, err := s.ReviewDraft(ctx, "vi", "how-kteam", "p1", "")
	require.NoError(t, err)
	_, err = s.WriteDraft(ctx, "vi", review.Token, "how-kteam", "p1", "")
	require.NoError(t, err)
	_, err = s.EditDraft(ctx, "how-kteam", "p1", "", "Nội dung.")
	require.Equal(t, "draft.not_ready", fault.CodeOf(err))
	m, err = s.OwnDraft(ctx, "how-kteam", "p1")
	require.NoError(t, err)
	require.Equal(t, Written, m.State)
	require.Empty(t, m.Problem)
}

func TestWithoutAPostTheProfileGoes(t *testing.T) {
	s, site := signedInFor(t)
	ctx := t.Context()
	require.NoError(t, s.Places.(interface {
		SaveProfile(ctx context.Context, siteID string, p directory.Profile) error
	}).SaveProfile(ctx, "s1", directory.Profile{Short: " Cà phê rang xay. ", Long: "Xưởng rang cà phê ở Đà Lạt.", Category: "Cà phê", Email: "a@doigio.vn", Phone: "0900"}))

	review, err := s.ReviewDraft(ctx, "vi", "trang-vang", FromProfile, "")
	require.NoError(t, err)
	o := review.Order
	require.Nil(t, o.Post)
	require.Equal(t, &About{Short: "Cà phê rang xay.", Long: "Xưởng rang cà phê ở Đà Lạt.", Category: "Cà phê"}, o.About)
	// Only what describes the website goes: no email, phone or address.
	require.Equal(t, []string{"about", "instruction", "place"}, keys(site.estimates[0]))
	require.Equal(t, map[string]any{"short": "Cà phê rang xay.", "long": "Xưởng rang cà phê ở Đà Lạt.", "category": "Cà phê"}, site.estimates[0]["about"])

	site.answerTask(func(int) string { return succeeded })
	d, err := s.WriteDraft(ctx, "vi", review.Token, "trang-vang", FromProfile, "")
	require.NoError(t, err)
	require.Equal(t, Written, d.State)
	require.Empty(t, d.PostTitle)
	kept, err := s.Drafts(ctx, "trang-vang")
	require.NoError(t, err)
	require.Len(t, kept, 1, "a text without a post is kept too")
	require.Equal(t, FromProfile, kept[0].PostID)
	require.Equal(t, d.Body, kept[0].Body)

	// The text of a post goes with the post; the one from the profile stays.
	review, err = s.ReviewDraft(ctx, "vi", "trang-vang", "p1", "")
	require.NoError(t, err)
	_, err = s.WriteDraft(ctx, "vi", review.Token, "trang-vang", "p1", "")
	require.NoError(t, err)
	_, err = s.DB.Exec("DELETE FROM post WHERE id = 'p1'")
	require.NoError(t, err)
	kept, err = s.Drafts(ctx, "trang-vang")
	require.NoError(t, err)
	require.Len(t, kept, 1)
	require.Equal(t, FromProfile, kept[0].PostID)
}
