package talk

import (
	"net/url"
	"slices"
	"strings"

	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/website"
)

// language holds what makes people's questions recognizable in one language.
type language struct {
	questions []string
	forums    []string
}

var languages = map[string]language{
	"vi": {[]string{"có ai", "nên mua", "xin tư vấn", "cho hỏi", "loại nào tốt"}, []string{"voz.vn", "tinhte.vn", "webtretho.com", "otofun.net"}},
	"en": {[]string{"how do I", "can anyone recommend", "looking for", "best way to", "alternative to"}, nil},
	"fr": {[]string{"comment", "quelqu'un connaît", "je cherche", "quel est le meilleur"}, nil},
	"de": {[]string{"wie kann ich", "kann jemand empfehlen", "ich suche", "welches ist das beste"}, nil},
	"es": {[]string{"cómo puedo", "alguien recomienda", "estoy buscando", "cuál es el mejor"}, nil},
	"ja": {[]string{"おすすめ", "教えてください", "どうすれば"}, nil},
	"ko": {[]string{"추천", "어떻게", "질문"}, nil},
}

// Parts of addresses that forum software uses for threads.
var threadPaths = []string{"inurl:forum", "inurl:threads", "inurl:viewtopic", "inurl:showthread", "inurl:topic"}

// Languages lists the supported language codes.
func Languages() []string {
	out := make([]string, 0, len(languages))
	for code := range languages {
		out = append(out, code)
	}
	slices.Sort(out)
	return out
}

func anyOf(terms []string, quote bool) string {
	out := slices.Clone(terms)
	if quote {
		for i, t := range out {
			out[i] = `"` + t + `"`
		}
	}
	return "(" + strings.Join(out, " OR ") + ")"
}

func sites(hosts []string) []string {
	out := make([]string, len(hosts))
	for i, h := range hosts {
		out[i] = "site:" + h
	}
	return out
}

func address(base string, pairs ...string) string {
	q := url.Values{}
	for i := 0; i+1 < len(pairs); i += 2 {
		if pairs[i+1] != "" {
			q.Set(pairs[i], pairs[i+1])
		}
	}
	return base + "?" + q.Encode()
}

// Build turns a keyword into searches for conversations.
func Build(q Query) ([]Search, error) {
	// Quotes would end the phrase early.
	keyword := strings.Join(strings.Fields(strings.ReplaceAll(q.Keyword, `"`, " ")), " ")
	if keyword == "" {
		return nil, fault.New("talk.needs_keyword")
	}
	lang, ok := languages[q.Language]
	if !ok {
		return nil, fault.New("talk.unknown_language")
	}
	if !slices.Contains([]string{"", "week", "month", "year"}, q.Within) {
		return nil, fault.New("talk.unknown_age")
	}
	if q.Exact {
		keyword = `"` + keyword + `"`
	}
	without := ""
	if strings.TrimSpace(q.Without) != "" {
		u, err := website.Address(q.Without)
		if err != nil {
			return nil, err
		}
		without = " -site:" + strings.TrimPrefix(u.Hostname(), "www.")
	}
	age := map[string]string{"week": "qdr:w", "month": "qdr:m", "year": "qdr:y"}[q.Within]
	google := func(name, query string) Search {
		return Search{Name: name, Place: "Google", Query: query, URL: address("https://www.google.com/search", "q", query, "hl", q.Language, "lr", "lang_"+q.Language, "tbs", age)}
	}
	bing := func(name, query string) Search {
		return Search{Name: name, Place: "Bing", Query: query, URL: address("https://www.bing.com/search", "q", query, "setlang", q.Language)}
	}
	questions := keyword + " " + anyOf(lang.questions, true) + without
	forums := keyword + " " + anyOf(threadPaths, false) + without
	out := []Search{
		google("questions", questions),
		google("forums", forums),
		google("reddit", keyword+" site:reddit.com"),
		google("quora", keyword+" "+anyOf([]string{"site:quora.com", "site:" + q.Language + ".quora.com"}, false)),
		google("facebook_groups", keyword+" site:facebook.com/groups"),
	}
	if len(lang.forums) > 0 {
		out = append(out, google("local_forums", keyword+" "+anyOf(sites(lang.forums), false)))
	}
	out = append(out,
		bing("questions", questions),
		bing("forums", forums),
		Search{Name: "inside", Place: "Reddit", Query: keyword, URL: address("https://www.reddit.com/search/", "q", keyword, "type", "posts", "sort", "new", "t", q.Within)},
		Search{Name: "inside", Place: "Quora", Query: keyword, URL: address("https://www.quora.com/search", "q", keyword, "type", "question")},
	)
	if q.Language == "en" {
		out = append(out, Search{Name: "inside", Place: "Hacker News", Query: keyword, URL: address("https://hn.algolia.com/", "q", keyword, "type", "story", "sort", "byDate")})
	}
	return out, nil
}
