package publish

import (
	"strings"
	"unicode"
)

// specs are the kinds of places that take posts through an API, as their documentation said
// on 2026-12-23. The catalog also names WordPress.com, HedgeDoc and TidyPub: WordPress.com
// gives keys only to registered apps that keep a secret, which an open app cannot; the demo
// of HedgeDoc takes no notes without an account and deletes them daily; TidyPub has no API.
// Their posts are placed by hand, like everywhere else.
var specs = []Spec{
	{Kind: "discourse", Name: "Discourse", Sign: ByBrowser, Title: true, MinTitle: 15, MaxTitle: 255, Choice: Category, NeedChoice: true},
	{Kind: "writefreely", Name: "WriteFreely", Sign: ByPassword, Title: true, Choice: Blog, NeedChoice: true},
	{Kind: "devto", Name: "DEV", API: "https://dev.to", Sign: ByKey, Help: "https://dev.to/settings/extensions", Title: true, MaxTitle: 128, Tags: 4, tag: devtoTag},
	{
		Kind: "hashnode", Name: "Hashnode", API: "https://gql-beta.hashnode.com", Sign: ByKey, Help: "https://hashnode.com/settings/developer",
		Title: true, MaxTitle: 250, Tags: 5, Choice: Blog, NeedChoice: true, postReads: true,
	},
	{Kind: "bluesky", Name: "Bluesky", API: "https://bsky.social", Sign: ByAppPassword, Help: "https://bsky.app/settings/app-passwords", Limit: 300},
	{
		Kind: "tumblr", Name: "Tumblr", API: "https://api.tumblr.com", Sign: ByApp, Help: "https://www.tumblr.com/oauth/apps",
		Title: true, Tags: 10, Choice: Blog, NeedChoice: true,
	},
	{Kind: "qiita", Name: "Qiita", API: "https://qiita.com", Sign: ByKey, Help: "https://qiita.com/settings/applications", Title: true, MaxTitle: 255, Tags: 5, NeedTags: true, tag: qiitaTag},
	{Kind: "gist", Name: "GitHub Gist", API: "https://api.github.com", Sign: ByKey, Help: "https://github.com/settings/tokens", Title: true, MaxTitle: 255},
	{Kind: "mastodon", Name: "Mastodon", Sign: ByKey, Help: "https://{host}/settings/applications"},
	{Kind: "lemmy", Name: "Lemmy", Sign: ByPassword, Title: true, MinTitle: 3, MaxTitle: 200, Choice: Community, NeedChoice: true},
	{Kind: "telegraph", Name: "Telegraph", API: "https://api.telegra.ph", Sign: ByCreate, Title: true, MaxTitle: 256},
	{Kind: "microblog", Name: "Micro.blog", API: "https://micro.blog", Sign: ByKey, Help: "https://micro.blog/account/apps", Title: true, Choice: Blog},
	{Kind: "markdrop", Name: "Markdrop", API: "https://api.markdrop.in", Sign: Nobody, Title: true, MaxTitle: 200, Anonymous: true},
	{Kind: "rentry", Name: "Rentry", API: "https://rentry.co", Sign: Nobody, Title: true, Anonymous: true},
	{Kind: "brewpage", Name: "BrewPage", API: "https://brewpage.app", Sign: Nobody, Title: true, Anonymous: true, Expires: 30},
}

var drivers = map[string]driver{
	"discourse":   {signIn: discourseSignIn, targets: discourseTargets, send: discourseSend},
	"writefreely": {signIn: writefreelySignIn, targets: writefreelyTargets, send: writefreelySend},
	"devto":       {signIn: devtoSignIn, send: devtoSend},
	"hashnode":    {signIn: hashnodeSignIn, send: hashnodeSend},
	"bluesky":     {signIn: blueskySignIn, send: blueskySend},
	"tumblr":      {signIn: tumblrSignIn, targets: tumblrTargets, send: tumblrSend},
	"qiita":       {signIn: qiitaSignIn, send: qiitaSend},
	"gist":        {signIn: gistSignIn, send: gistSend},
	"mastodon":    {signIn: mastodonSignIn, send: mastodonSend},
	"lemmy":       {signIn: lemmySignIn, targets: lemmyTargets, send: lemmySend},
	"telegraph":   {signIn: telegraphSignIn, send: telegraphSend},
	"microblog":   {signIn: microblogSignIn, targets: microblogTargets, send: microblogSend},
	"markdrop":    {send: markdropSend},
	"rentry":      {send: rentrySend},
	"brewpage":    {send: brewpageSend},
}

// DEV takes tags of letters and digits only.
func devtoTag(t string) string {
	return strings.Map(func(r rune) rune {
		if r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			return unicode.ToLower(r)
		}
		return -1
	}, t)
}

// Qiita takes tags without spaces.
func qiitaTag(t string) string { return strings.Join(strings.Fields(t), "-") }

// slug is a tag or a file name in plain letters, digits and dashes.
func slug(t string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(t) {
		switch {
		case r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)):
			b.WriteRune(r)
			dash = false
		case !dash && b.Len() > 0:
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

// withTitle puts the title on top of a page that has no field for it.
func withTitle(title, body string) string {
	if title == "" || strings.HasPrefix(strings.TrimSpace(body), "#") {
		return body
	}
	return "# " + title + "\n\n" + body
}

// language is the two letters of a language, as places want it.
func language(l string) string {
	if len(l) >= 2 && l != "INT" {
		return strings.ToLower(l[:2])
	}
	return ""
}

func or(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
