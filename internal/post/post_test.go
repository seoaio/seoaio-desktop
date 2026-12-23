package post_test

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"seoaio/desktop/internal/confirm"
	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/post"
	"seoaio/desktop/internal/secret/secrettest"
	"seoaio/desktop/internal/store/storetest"
	"seoaio/desktop/internal/website"
	"seoaio/desktop/internal/wordpress"
	"seoaio/desktop/internal/wordpress/wptest"
)

// here and there are websites on SEOAIO.
const here, there = "site-1", "site-2"

// setup is the whole feature with two WordPress websites and one that is filled by hand.
type setup struct {
	posts        *post.Service
	sites        *website.Service
	desk         *confirm.Desk
	a, b         *wptest.Site
	idA, idB, id string // websites A, B and the post
	hand         string
	in           post.Input
}

func start(t *testing.T) *setup {
	t.Helper()
	db, _ := storetest.Open(t)
	s := &setup{a: wptest.New(t), b: wptest.New(t), desk: confirm.NewDesk()}
	s.sites = &website.Service{Repo: website.Storage{DB: db}, Vault: &secrettest.Vault{}, Tester: wordpress.Client{}}
	s.posts = &post.Service{Repo: post.Storage{DB: db}, Websites: s.sites, Blog: wordpress.Client{}, Desk: s.desk}
	add := func(name, url string, kind website.Kind) string {
		w, err := s.sites.Save(t.Context(), website.Input{Name: name, URL: url, Kind: kind, Username: wptest.Username, Password: wptest.Password, AllowLocal: true})
		require.NoError(t, err)
		return w.ID
	}
	s.idA, s.idB = add("A", s.a.URL, website.WordPress), add("B", s.b.URL, website.WordPress)
	s.hand = add("C", "https://c.example", website.Other)
	s.in = post.Input{
		Title: "Cà phê <ngon>", Body: "Đoạn **một**.\ndòng hai", Link: "https://shop.example/ca-phe", LinkText: "Cà phê [Đà Lạt]", Tags: []string{"SEO", "cà phê", "seo", " "},
		Versions: []post.VersionInput{{WebsiteID: s.idA, Intro: "Mở đầu cho A."}, {WebsiteID: s.idB, Intro: "Lời khác hẳn cho B."}, {WebsiteID: s.hand}},
	}
	p, err := s.posts.Save(t.Context(), here, s.in)
	require.NoError(t, err)
	s.id, s.in.ID = p.ID, p.ID
	return s
}

func code(t *testing.T, want string, err error) {
	t.Helper()
	require.Equal(t, want, fault.CodeOf(err), "%v", err)
}

func (s *setup) review(t *testing.T) post.Review {
	t.Helper()
	r, err := s.posts.Review(t.Context(), s.id, s.idA, wordpress.Draft)
	require.NoError(t, err)
	return r
}

func (s *setup) version(t *testing.T, websiteID string) post.Version {
	t.Helper()
	p, err := s.posts.Get(t.Context(), s.id)
	require.NoError(t, err)
	for _, v := range p.Versions {
		if v.WebsiteID == websiteID {
			return v
		}
	}
	t.Fatal("no such version")
	return post.Version{}
}

func TestNothingIsSentBeforeTheConfirmation(t *testing.T) {
	s := start(t)
	_, err := s.posts.Prepare(t.Context(), s.id)
	require.NoError(t, err)
	r := s.review(t)
	_, err = s.posts.List(t.Context(), here)
	require.NoError(t, err)
	require.Empty(t, s.a.Writes(), "saving, preparing and reviewing only read")

	for _, token := range []string{"", "guess", r.Token + "x"} {
		_, err = s.posts.Send(t.Context(), token, s.id, s.idA, wordpress.Draft)
		code(t, "confirm.missing", err)
	}
	require.Empty(t, s.a.Writes())
	require.Equal(t, post.Open, s.version(t, s.idA).State)
}

func TestExactlyTheReviewedContentIsSent(t *testing.T) {
	s := start(t)
	r := s.review(t)
	require.Equal(t, "A", r.WebsiteName)
	require.Equal(t, "Biên tập", r.Account)
	require.Equal(t, wordpress.Submission{
		PostURL:  s.a.URL + "/?rest_route=%2Fwp%2Fv2%2Fposts",
		TagURL:   s.a.URL + "/?rest_route=%2Fwp%2Fv2%2Ftags",
		Username: wptest.Username,
		Title:    "Cà phê <ngon>",
		HTML:     "<p>Mở đầu cho A.</p>\n<p>Đoạn <strong>một</strong>.<br>\ndòng hai</p>\n<p><a href=\"https://shop.example/ca-phe\">Cà phê [Đà Lạt]</a></p>",
		Status:   wordpress.Draft,
		Tags:     []wordpress.Tag{{ID: 7, Name: "SEO"}, {Name: "cà phê", New: true}},
	}, r.Submission)

	v, err := s.posts.Send(t.Context(), r.Token, s.id, s.idA, wordpress.Draft)
	require.NoError(t, err)
	require.Equal(t, []wptest.Request{
		{Method: http.MethodPost, Route: "/wp/v2/tags", Body: map[string]any{"name": "cà phê"}},
		{Method: http.MethodPost, Route: "/wp/v2/posts", Body: map[string]any{
			"title": r.Submission.Title, "content": r.Submission.HTML, "status": "draft", "tags": []any{7.0, 101.0},
		}},
	}, s.a.Writes())
	require.Empty(t, s.b.Requests(), "the other website hears nothing")
	require.Equal(t, post.Sent, v.State)
	require.Equal(t, s.a.URL+"/?p=42", v.RemoteURL)
	require.Equal(t, "draft", s.version(t, s.idA).SentAs)
}

func TestTokenWorksOnce(t *testing.T) {
	s := start(t)
	r := s.review(t)
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() { _, _ = s.posts.Send(context.Background(), r.Token, s.id, s.idA, wordpress.Draft) })
	}
	wg.Wait()
	posts := 0
	for _, w := range s.a.Writes() {
		if w.Route == "/wp/v2/posts" {
			posts++
		}
	}
	require.Equal(t, 1, posts)

	// The next review says that there is a post already.
	require.Equal(t, post.Sent, s.review(t).Before.State)
}

func TestEveryChangeAfterTheReviewStopsSending(t *testing.T) {
	for name, change := range map[string]func(t *testing.T, s *setup){
		"title": func(_ *testing.T, s *setup) { s.in.Title = "Khác" },
		"body":  func(_ *testing.T, s *setup) { s.in.Body += "." },
		"intro": func(_ *testing.T, s *setup) { s.in.Versions[0].Intro = "Khác" },
		"link":  func(_ *testing.T, s *setup) { s.in.Link = "https://other.example" },
		"label": func(_ *testing.T, s *setup) { s.in.LinkText = "Khác" },
		"tags":  func(_ *testing.T, s *setup) { s.in.Tags = []string{"SEO"} },
		"address of the website": func(t *testing.T, s *setup) {
			_, err := s.sites.Save(t.Context(), website.Input{ID: s.idA, URL: s.b.URL, Kind: website.WordPress, Username: wptest.Username, Password: wptest.Password, AllowLocal: true})
			require.NoError(t, err)
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := start(t)
			r := s.review(t)
			change(t, s)
			_, err := s.posts.Save(t.Context(), here, s.in)
			require.NoError(t, err)
			_, err = s.posts.Send(t.Context(), r.Token, s.id, s.idA, wordpress.Draft)
			code(t, "confirm.changed", err)
			require.Empty(t, s.a.Writes())
			require.Empty(t, s.b.Writes())
		})
	}
}

func TestTokenIsForOneWebsiteAndOneStatus(t *testing.T) {
	s := start(t)
	r := s.review(t)
	_, err := s.posts.Send(t.Context(), r.Token, s.id, s.idA, wordpress.Publish)
	code(t, "confirm.changed", err)
	r = s.review(t)
	_, err = s.posts.Send(t.Context(), r.Token, s.id, s.idB, wordpress.Draft)
	code(t, "confirm.changed", err)
	require.Empty(t, s.a.Writes())
	require.Empty(t, s.b.Writes())
}

func TestTokenDiesWithTimeAndWithTheApp(t *testing.T) {
	s := start(t)
	r := s.review(t)
	s.desk.Now = func() time.Time { return time.Now().Add(confirm.Life + time.Minute) }
	_, err := s.posts.Send(t.Context(), r.Token, s.id, s.idA, wordpress.Draft)
	code(t, "confirm.expired", err)

	s.desk.Now = time.Now
	r = s.review(t)
	s.posts.Desk = confirm.NewDesk() // the app was started again
	_, err = s.posts.Send(t.Context(), r.Token, s.id, s.idA, wordpress.Draft)
	code(t, "confirm.missing", err)
	require.Empty(t, s.a.Writes())
}

func TestTheSenderItselfDemandsATicket(t *testing.T) {
	s := start(t)
	r := s.review(t)
	_, access, err := s.sites.Access(t.Context(), s.idA)
	require.NoError(t, err)
	_, err = wordpress.Client{}.Send(t.Context(), confirm.Ticket{}, access, r.Submission)
	code(t, "confirm.missing", err)

	ticket, err := s.desk.Redeem(r.Token, r.Submission)
	require.NoError(t, err)
	other := r.Submission
	other.HTML += "<p>more</p>"
	_, err = wordpress.Client{}.Send(t.Context(), ticket, access, other)
	code(t, "confirm.changed", err)
	other = r.Submission
	other.PostURL = wordpress.PostURL(s.b.URL)
	_, err = wordpress.Client{}.Send(t.Context(), ticket, access, other)
	code(t, "confirm.changed", err)
	require.Empty(t, s.a.Writes())
	require.Empty(t, s.b.Writes())
}

func onPost(answer func(w http.ResponseWriter)) func(http.ResponseWriter, wptest.Request) bool {
	return func(w http.ResponseWriter, r wptest.Request) bool {
		if r.Method != http.MethodPost || r.Route != "/wp/v2/posts" {
			return false
		}
		answer(w)
		return true
	}
}

func TestWhatTheWebsiteAnswers(t *testing.T) {
	for name, c := range map[string]struct {
		answer func(w http.ResponseWriter)
		code   string
		state  post.State
	}{
		"refused": {func(w http.ResponseWriter) {
			wptest.Refuse(w, 403, "rest_cannot_create", "Sorry, you are not allowed.")
		}, "wordpress.refused", post.Open},
		"redirect": {func(w http.ResponseWriter) {
			w.Header().Set("Location", "https://else.example")
			w.WriteHeader(http.StatusTemporaryRedirect)
		}, "wordpress.moved", post.Open},
		// The post may exist in these cases, and the person has to know.
		"server error": {func(w http.ResponseWriter) { w.WriteHeader(http.StatusBadGateway) }, "wordpress.unsure", post.Unsure},
		"cut off": {func(w http.ResponseWriter) {
			conn, _, err := w.(http.Hijacker).Hijack()
			if err == nil {
				_ = conn.Close()
			}
		}, "wordpress.unsure", post.Unsure},
		"no json": {func(w http.ResponseWriter) { _, _ = w.Write([]byte("<html>")) }, "wordpress.unsure", post.Unsure},
	} {
		t.Run(name, func(t *testing.T) {
			s := start(t)
			s.a.Answer = onPost(c.answer)
			_, err := s.posts.Send(t.Context(), s.review(t).Token, s.id, s.idA, wordpress.Draft)
			code(t, c.code, err)
			require.Equal(t, c.state, s.version(t, s.idA).State)
			// Nothing is tried again on its own.
			posts := 0
			for _, w := range s.a.Writes() {
				if w.Route == "/wp/v2/posts" {
					posts++
				}
			}
			require.Equal(t, 1, posts)
		})
	}
}

func TestAccountThatMayNotPublish(t *testing.T) {
	s := start(t)
	s.a.ReadOnly = true
	_, err := s.posts.Review(t.Context(), s.id, s.idA, wordpress.Publish)
	code(t, "post.cannot_publish", err)
	s.review(t) // a draft is fine
}

func TestReviewRefuses(t *testing.T) {
	s := start(t)
	_, err := s.posts.Review(t.Context(), s.id, s.hand, wordpress.Draft)
	code(t, "website.not_wordpress", err)
	_, err = s.posts.Review(t.Context(), s.id, "nope", wordpress.Draft)
	code(t, "post.website_not_chosen", err)
	_, err = s.posts.Review(t.Context(), s.id, s.idA, "future")
	code(t, "post.unknown_status", err)
	s.in.Body, s.in.Link, s.in.Versions[0].Intro = "", "", ""
	_, err = s.posts.Save(t.Context(), here, s.in)
	require.NoError(t, err)
	_, err = s.posts.Review(t.Context(), s.id, s.idA, wordpress.Draft)
	code(t, "post.empty", err)
}

func TestPrepareForTheClipboard(t *testing.T) {
	s := start(t)
	p, err := s.posts.Prepare(t.Context(), s.id)
	require.NoError(t, err)
	require.Len(t, p.Copies, 3)
	c := p.Copies[2]
	require.Equal(t, s.hand, c.WebsiteID)
	require.Equal(t, "Đoạn **một**.\ndòng hai\n\n[Cà phê \\[Đà Lạt\\]](<https://shop.example/ca-phe>)", c.Text)
	require.Equal(t, "SEO, cà phê", c.Tags)
	require.Equal(t, "https://shop.example/ca-phe", c.Link)
}

func TestLinkIsNotAddedTwice(t *testing.T) {
	s := start(t)
	s.in.Body = "Xem [ở đây](https://shop.example/ca-phe)."
	_, err := s.posts.Save(t.Context(), here, s.in)
	require.NoError(t, err)
	require.Equal(t, 1, strings.Count(s.review(t).Submission.HTML, "shop.example"))
}

func TestWarnsAboutDuplicateContent(t *testing.T) {
	s := start(t)
	s.in.Body = strings.Repeat("Một đoạn văn đủ dài để hai website giống nhau thật sự. ", 1) + strings.Join(strings.Fields("a b c d e f g h i j k l m n o p q r s t u v w x y z aa bb cc dd ee ff gg hh ii jj kk"), " ")
	twins := func(a, b, c string) []post.Twin {
		s.in.Versions = []post.VersionInput{{WebsiteID: s.idA, Intro: a}, {WebsiteID: s.idB, Intro: b}, {WebsiteID: s.hand, Intro: c}}
		_, err := s.posts.Save(t.Context(), here, s.in)
		require.NoError(t, err)
		p, err := s.posts.Prepare(t.Context(), s.id)
		require.NoError(t, err)
		return p.Twins
	}
	long := func(word string) string {
		return strings.Join(strings.Fields(strings.Repeat(word+"1 "+word+"2 "+word+"3 "+word+"4 "+word+"5 ", 1)+manyWords(word)), " ")
	}
	require.Len(t, twins("", "", ""), 3)
	require.Equal(t, 100, twins("", "", "")[0].Percent)
	require.Equal(t, []post.Twin{{WebsiteA: s.idA, WebsiteB: s.idB, Percent: 100}}, twins("Giống.", "giống!", long("khác")), "letter case and punctuation make no difference")
	near := twins("Chào A.", "Chào B.", long("khác"))
	require.Len(t, near, 1, "two words more do not make a new text")
	require.Less(t, near[0].Percent, 100)
	require.Empty(t, twins(long("một"), long("hai"), long("ba")))

	twins("", "", long("khác"))
	r := s.review(t)
	require.Equal(t, []post.Twin{{WebsiteA: s.idA, WebsiteB: s.idB, Percent: 100}}, r.Twins, "the confirmation warns too")
}

func manyWords(seed string) string {
	out := make([]string, 40)
	for i := range out {
		out[i] = seed + strings.Repeat("x", i)
	}
	return strings.Join(out, " ")
}

func TestSentVersionStaysOnRecord(t *testing.T) {
	s := start(t)
	_, err := s.posts.Send(t.Context(), s.review(t).Token, s.id, s.idA, wordpress.Draft)
	require.NoError(t, err)
	s.in.Versions = s.in.Versions[1:]
	p, err := s.posts.Save(t.Context(), here, s.in)
	require.NoError(t, err)
	require.Len(t, p.Versions, 3)
	require.Equal(t, post.Sent, s.version(t, s.idA).State)
}

func TestMarkPlaced(t *testing.T) {
	s := start(t)
	v, err := s.posts.MarkPlaced(t.Context(), s.id, s.hand, "c.example/bai-viet")
	require.NoError(t, err)
	require.Equal(t, post.Placed, v.State)
	require.Equal(t, "https://c.example/bai-viet", s.version(t, s.hand).RemoteURL)
	_, err = s.posts.MarkPlaced(t.Context(), s.id, s.hand, "")
	require.NoError(t, err)
	require.Equal(t, post.Open, s.version(t, s.hand).State)
	_, err = s.posts.MarkPlaced(t.Context(), s.id, s.hand, "javascript:alert(1)")
	code(t, "address.invalid", err)
}

func TestSaveAndDelete(t *testing.T) {
	s := start(t)
	p, err := s.posts.Get(t.Context(), s.id)
	require.NoError(t, err)
	require.Equal(t, []string{"SEO", "cà phê"}, p.Tags)
	_, err = s.posts.Save(t.Context(), here, post.Input{Title: " "})
	code(t, "post.needs_title", err)
	_, err = s.posts.Save(t.Context(), here, post.Input{Title: "x", Tags: strings.Fields(manyWords("t"))})
	code(t, "post.too_many_tags", err)
	_, err = s.posts.Save(t.Context(), here, post.Input{Title: "x", Versions: []post.VersionInput{{WebsiteID: s.idA}, {WebsiteID: s.idA}}})
	code(t, "post.website_twice", err)

	require.NoError(t, s.sites.Delete(t.Context(), s.idB))
	list, err := s.posts.List(t.Context(), here)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Len(t, list[0].Versions, 2)
	require.NoError(t, s.posts.Delete(t.Context(), s.id))
	_, err = s.posts.Get(t.Context(), s.id)
	code(t, "post.not_found", err)
}

// A post belongs to the website it was written for, and only shows there.
func TestPostsBelongToOneWebsite(t *testing.T) {
	s := start(t)
	other, err := s.posts.Save(t.Context(), there, post.Input{Title: "Cho website khác"})
	require.NoError(t, err)
	require.Equal(t, there, other.SiteID)
	list, err := s.posts.List(t.Context(), here)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Equal(t, s.id, list[0].ID)
	require.Equal(t, here, list[0].SiteID)
	list, err = s.posts.List(t.Context(), there)
	require.NoError(t, err)
	require.Len(t, list, 1)

	// Changing it keeps it where it is, and a post of another website cannot be changed from here.
	s.in.Title = "Đổi tên"
	p, err := s.posts.Save(t.Context(), here, s.in)
	require.NoError(t, err)
	require.Equal(t, here, p.SiteID)
	_, err = s.posts.Save(t.Context(), there, s.in)
	code(t, "post.not_found", err)
}
