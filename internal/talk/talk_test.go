package talk

import (
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/store/storetest"
)

// here and there are websites on SEOAIO.
const here, there = "site-1", "site-2"

func find(t *testing.T, list []Search, name, place string) (Search, url.Values) {
	t.Helper()
	for _, s := range list {
		if s.Name == name && s.Place == place {
			u, err := url.Parse(s.URL)
			require.NoError(t, err)
			return s, u.Query()
		}
	}
	t.Fatalf("no search %s in %s", name, place)
	return Search{}, nil
}

func TestBuildVietnamese(t *testing.T) {
	list, err := Build(Query{Keyword: ` máy  "pha" cà phê `, Language: "vi", Exact: true, Within: "month", Without: "https://www.shop.example/x"})
	require.NoError(t, err)
	s, q := find(t, list, "questions", "Google")
	require.Equal(t, `"máy pha cà phê" ("có ai" OR "nên mua" OR "xin tư vấn" OR "cho hỏi" OR "loại nào tốt") -site:shop.example`, s.Query)
	require.Equal(t, url.Values{"q": {s.Query}, "hl": {"vi"}, "lr": {"lang_vi"}, "tbs": {"qdr:m"}}, q)
	s, _ = find(t, list, "local_forums", "Google")
	require.Contains(t, s.Query, "site:voz.vn OR site:tinhte.vn")
	_, q = find(t, list, "inside", "Reddit")
	require.Equal(t, url.Values{"q": {`"máy pha cà phê"`}, "type": {"posts"}, "sort": {"new"}, "t": {"month"}}, q)
	find(t, list, "forums", "Bing")
	find(t, list, "quora", "Google")
	for _, s := range list {
		require.True(t, strings.HasPrefix(s.URL, "https://"), s.URL)
	}
}

func TestBuildEveryLanguage(t *testing.T) {
	require.Contains(t, Languages(), "vi")
	require.Contains(t, Languages(), "en")
	for _, lang := range Languages() {
		list, err := Build(Query{Keyword: "x", Language: lang})
		require.NoError(t, err)
		require.GreaterOrEqual(t, len(list), 9)
		_, q := find(t, list, "questions", "Google")
		require.NotContains(t, q, "tbs")
	}
}

func TestBuildRefuses(t *testing.T) {
	for want, q := range map[string]Query{
		"talk.needs_keyword":    {Keyword: ` "" `, Language: "vi"},
		"talk.unknown_language": {Keyword: "x", Language: "xx"},
		"talk.unknown_age":      {Keyword: "x", Language: "vi", Within: "day"},
		"address.invalid":       {Keyword: "x", Language: "vi", Without: "ftp://x"},
	} {
		_, err := Build(q)
		require.Equal(t, want, fault.CodeOf(err))
	}
}

func TestThreads(t *testing.T) {
	db, _ := storetest.Open(t)
	s := &Service{Repo: Storage{DB: db}}
	a, err := s.Save(t.Context(), here, Input{URL: "voz.vn/t/chu-de.1/", Keyword: "cà phê"})
	require.NoError(t, err)
	require.Equal(t, ToAnswer, a.State)
	require.Equal(t, "voz.vn/t/chu-de.1/", a.Title)
	b, err := s.Save(t.Context(), here, Input{URL: "https://reddit.com/r/x", Title: "B", Reply: "Bản nháp\ncó hai dòng"})
	require.NoError(t, err)

	_, err = s.Save(t.Context(), here, Input{ID: b.ID, URL: b.URL, Title: "B", State: Answered, Reply: b.Reply})
	require.NoError(t, err)
	list, err := s.List(t.Context(), here)
	require.NoError(t, err)
	require.Len(t, list, 2)
	require.Equal(t, a.ID, list[0].ID, "what is still to answer comes first")
	require.Equal(t, "Bản nháp\ncó hai dòng", list[1].Reply)

	for want, in := range map[string]Input{
		"talk.saved_already":  {URL: a.URL},
		"talk.unknown_state":  {URL: "https://a.example", State: "later"},
		"talk.reply_too_long": {URL: "https://a.example", Reply: strings.Repeat("ă", maxReply+1)},
		"talk.not_found":      {ID: "nope", URL: "https://a.example"},
		"address.invalid":     {URL: "javascript:alert(1)"},
	} {
		_, err := s.Save(t.Context(), here, in)
		require.Equal(t, want, fault.CodeOf(err))
	}
	require.NoError(t, s.Delete(t.Context(), a.ID))
	require.Equal(t, "talk.not_found", fault.CodeOf(s.Delete(t.Context(), a.ID)))
}

// A thread is saved for one website; the same address may be saved for another one too.
func TestThreadsBelongToOneWebsite(t *testing.T) {
	db, _ := storetest.Open(t)
	s := &Service{Repo: Storage{DB: db}}
	a, err := s.Save(t.Context(), here, Input{URL: "https://voz.vn/t/1/"})
	require.NoError(t, err)
	b, err := s.Save(t.Context(), there, Input{URL: "https://voz.vn/t/1/"})
	require.NoError(t, err)
	require.NotEqual(t, a.ID, b.ID)
	for site, id := range map[string]string{here: a.ID, there: b.ID} {
		list, err := s.List(t.Context(), site)
		require.NoError(t, err)
		require.Len(t, list, 1)
		require.Equal(t, id, list[0].ID)
		require.Equal(t, site, list[0].SiteID)
	}
	_, err = s.Save(t.Context(), there, Input{ID: a.ID, URL: a.URL})
	require.Equal(t, "talk.not_found", fault.CodeOf(err))
}
