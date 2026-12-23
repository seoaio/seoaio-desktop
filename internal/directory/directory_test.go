package directory

import (
	"net/url"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/require"

	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/store/storetest"
)

// service returns the usecases and a website on SEOAIO.
func service(t *testing.T) (*Service, string) {
	t.Helper()
	db, _ := storetest.Open(t)
	return &Service{Repo: Storage{DB: db}}, "site-1"
}

func TestBuiltinList(t *testing.T) {
	list, err := Builtin()
	require.NoError(t, err)
	// As many places as WriAI offers (640).
	require.GreaterOrEqual(t, len(list), 640)
	publishers := []string{"devto", "hashnode", "discourse", "wordpress", "tumblr", "bluesky", "gist", "mastodon", "writefreely", "lemmy",
		"telegraph", "microblog", "markdrop", "tidypub", "brewpage", "rentry", "hedgedoc", "qiita"}
	ids, urls, vietnamese, kinds := map[string]bool{}, map[string]bool{}, 0, map[Kind]int{}
	for _, d := range list {
		got, err := check(Input{ID: d.ID, Name: d.Name, URL: d.URL, Kind: d.Kind, Category: d.Category, Country: d.Country, Language: d.Language, Price: d.Price})
		require.NoError(t, err, d.Name)
		// What check does not know comes from the catalog.
		got.Own, got.Checked, got.Reached, got.Source, got.Home, got.Format, got.MaxLength = false, d.Checked, d.Reached, d.Source, d.Home, d.Format, d.MaxLength
		got.Rules, got.Topics, got.Priority, got.Publisher, got.Unverified = d.Rules, d.Topics, d.Priority, d.Publisher, d.Unverified
		require.Equal(t, d, got, "stored in its final form")
		switch d.Source {
		case "":
			require.Regexp(t, `^2\d{3}-\d\d-\d\d$`, d.Checked, "opened by us: %s", d.Name)
			require.False(t, d.Unverified, d.Name)
			require.Empty(t, d.Reached, "looked at, not only reached: %s", d.Name)
		case FromCatalog:
			require.Empty(t, d.Checked, "not opened by us: %s", d.Name)
			if d.Reached != "" {
				require.Regexp(t, `^2\d{3}-\d\d-\d\d$`, d.Reached, d.Name)
			}
		default:
			t.Fatalf("unknown source %q of %s", d.Source, d.Name)
		}
		require.Contains(t, []Format{Plain, Markdown, HTML}, d.Format, d.Name)
		require.True(t, d.MaxLength >= 0 && d.Priority >= 0 && d.Priority <= 100, d.Name)
		require.True(t, d.Publisher == "" || slices.Contains(publishers, d.Publisher), d.Name)
		require.LessOrEqual(t, utf8.RuneCountInString(d.Rules), 400, d.Name)
		for _, address := range []string{d.URL, d.Home} {
			if address == "" {
				continue
			}
			u, err := url.Parse(address)
			require.NoError(t, err)
			require.Equal(t, "https", u.Scheme, d.Name)
		}
		require.False(t, ids[d.ID] || urls[d.URL], "twice: %s", d.Name)
		ids[d.ID], urls[d.URL] = true, true
		kinds[d.Kind]++
		if d.Country == "VN" {
			vietnamese++
		}
	}
	require.GreaterOrEqual(t, vietnamese, 60)
	for _, k := range Kinds {
		require.Positive(t, kinds[k], "no place of kind %s", k)
	}
}

func TestMarks(t *testing.T) {
	s, w := service(t)
	list, err := s.List(t.Context(), w)
	require.NoError(t, err)
	id := list[0].ID
	require.Equal(t, Mark{State: ToDo}, list[0].Mark)
	m := Mark{State: Sent, Day: "2026-12-21", Note: "đợi duyệt"}
	require.NoError(t, s.SaveMark(t.Context(), w, id, m))
	m.State = Approved
	require.NoError(t, s.SaveMark(t.Context(), w, id, m))
	list, err = s.List(t.Context(), w)
	require.NoError(t, err)
	require.Equal(t, m, list[0].Mark)
	list, err = s.List(t.Context(), "")
	require.NoError(t, err)
	require.Equal(t, ToDo, list[0].Mark.State)

	require.Equal(t, "seoaio.no_site", fault.CodeOf(s.SaveMark(t.Context(), "", id, m)))
	other, err := s.List(t.Context(), "site-2")
	require.NoError(t, err)
	require.Equal(t, ToDo, other[0].Mark.State, "marks belong to one website")
	require.Equal(t, "directory.not_found", fault.CodeOf(s.SaveMark(t.Context(), w, "nope", m)))
	require.Equal(t, "directory.unknown_state", fault.CodeOf(s.SaveMark(t.Context(), w, id, Mark{State: "x"})))
	require.Equal(t, "directory.bad_day", fault.CodeOf(s.SaveMark(t.Context(), w, id, Mark{State: Sent, Day: "21/12/2026"})))
}

func TestOwnDirectories(t *testing.T) {
	s, w := service(t)
	d, err := s.Save(t.Context(), Input{URL: "danhba.example/them"})
	require.NoError(t, err)
	require.Equal(t, Directory{ID: d.ID, Name: "danhba.example", URL: "https://danhba.example/them", Kind: KindDirectory, Category: "general", Country: International,
		Language: "en", Price: Unknown, Format: Plain, Own: true}, d)
	require.NoError(t, s.SaveMark(t.Context(), w, d.ID, Mark{State: Sent}))
	_, err = s.Save(t.Context(), Input{ID: d.ID, Name: "Danh bạ", URL: d.URL, Kind: KindForum, Country: "vn", Language: "VI", Price: Paid})
	require.NoError(t, err)
	list, err := s.List(t.Context(), w)
	require.NoError(t, err)
	require.Equal(t, "Danh bạ", list[0].Name, "own entries come first")
	require.Equal(t, KindForum, list[0].Kind)
	require.Equal(t, Sent, list[0].Mark.State)

	builtin, err := Builtin()
	require.NoError(t, err)
	for want, in := range map[string]Input{
		"directory.known":            {URL: d.URL},
		"directory.unknown_category": {URL: "https://a.example", Category: "x"},
		"directory.unknown_kind":     {URL: "https://a.example", Kind: "x"},
		"directory.unknown_country":  {URL: "https://a.example", Country: "Vietnam"},
		"directory.unknown_language": {URL: "https://a.example", Language: "vie"},
		"directory.unknown_price":    {URL: "https://a.example", Price: "cheap"},
		"directory.not_found":        {ID: builtin[0].ID, URL: "https://a.example"}, // built-in entries cannot be changed
	} {
		_, err := s.Save(t.Context(), in)
		require.Equal(t, want, fault.CodeOf(err))
	}
	require.NoError(t, s.Delete(t.Context(), d.ID))
	marks, err := s.Repo.Marks(t.Context(), w)
	require.NoError(t, err)
	require.Empty(t, marks)
}

func TestCSVRoundTrip(t *testing.T) {
	from, _ := service(t)
	_, err := from.Save(t.Context(), Input{Name: `=HYPERLINK("x"), "Danh bạ"`, URL: "https://a.example", Kind: KindCommunity, Country: "VN", Language: "vi", Price: Both,
		Note: "-1 dòng\nhai", Category: "local"})
	require.NoError(t, err)
	data, err := from.Export(t.Context())
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(string(data), "\ufeffname,url,category,country,language,price,note,kind\n"))
	require.NotContains(t, string(data), "\n=")
	require.NotContains(t, string(data), "\n\"=", "a spreadsheet must not run it as a formula")

	to, _ := service(t)
	got, err := to.Import(t.Context(), data)
	require.NoError(t, err)
	require.Equal(t, Imported{Added: 1, Skipped: []SkippedLine{}}, got)
	a, err := from.Repo.List(t.Context())
	require.NoError(t, err)
	b, err := to.Repo.List(t.Context())
	require.NoError(t, err)
	b[0].ID = a[0].ID
	require.Equal(t, a, b)
	got, err = to.Import(t.Context(), data)
	require.NoError(t, err)
	require.Equal(t, 1, got.Known)
}

func TestImportKeepsGoodLines(t *testing.T) {
	s, _ := service(t)
	builtin, err := Builtin()
	require.NoError(t, err)
	got, err := s.Import(t.Context(), []byte("URL;Name;country\r\na.example;Một;vn\r\nnot a url;Hai;vn\r\n"+builtin[0].URL+";Có sẵn;vn\r\nb.example;Ba;Vietnam\r\n"))
	require.NoError(t, err)
	require.Equal(t, 1, got.Added)
	require.Equal(t, 1, got.Known)
	require.Equal(t, []SkippedLine{
		{Line: 3, Problem: fault.View{Code: "address.invalid", Args: []any{}}},
		{Line: 5, Problem: fault.View{Code: "directory.unknown_country", Args: []any{"VIETNAM"}}},
	}, got.Skipped)
	for want, data := range map[string]string{
		"csv.unreadable":    "",
		"csv.needs_url":     "name\nx",
		"csv.too_large":     strings.Repeat("x", MaxCSV+1),
		"csv.too_many_rows": "url\n" + strings.Repeat("-\n", maxRows+1),
	} {
		_, err := s.Import(t.Context(), []byte(data))
		require.Equal(t, want, fault.CodeOf(err))
	}
}

// The profile belongs to one website on SEOAIO and is empty until it is filled in.
func TestProfile(t *testing.T) {
	s, w := service(t)
	got, err := s.Profile(t.Context(), w)
	require.NoError(t, err)
	require.Equal(t, Profile{}, got)
	p := Profile{Short: " ngắn ", Long: "dài", Category: "SEO", Email: "a@example.com", Phone: "1", Address: "Hà Nội", LogoPath: "/x/logo.png"}
	require.NoError(t, s.SaveProfile(t.Context(), w, p))
	got, err = s.Profile(t.Context(), w)
	require.NoError(t, err)
	p.Short = "ngắn"
	require.Equal(t, p, got)
	other, err := s.Profile(t.Context(), "site-2")
	require.NoError(t, err)
	require.Equal(t, Profile{}, other)

	require.Equal(t, "seoaio.no_site", fault.CodeOf(s.SaveProfile(t.Context(), "", p)))
	require.Equal(t, "profile.short_too_long", fault.CodeOf(s.SaveProfile(t.Context(), w, Profile{Short: strings.Repeat("ă", 501)})))
	require.Equal(t, "profile.long_too_long", fault.CodeOf(s.SaveProfile(t.Context(), w, Profile{Long: strings.Repeat("ă", 10_001)})))
}
