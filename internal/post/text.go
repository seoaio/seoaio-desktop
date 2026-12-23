package post

import (
	"math"
	"strings"
	"unicode"

	"seoaio/desktop/internal/markup"
)

// The person writes for their own website, so their own HTML stays as it is, and a line
// break in the text is a line break in the post.
var toHTML = markup.HTML

var linkText = strings.NewReplacer(`\`, `\\`, `[`, `\[`, `]`, `\]`)

// Text is the post as one Markdown text, with its link.
func Text(p Post) string { return compose(p, "") }

// compose joins introduction, body and link. A link that the text already holds is not
// added again.
func compose(p Post, intro string) string {
	parts := []string{}
	for _, t := range []string{intro, p.Body} {
		if t = strings.TrimSpace(t); t != "" {
			parts = append(parts, t)
		}
	}
	text := strings.Join(parts, "\n\n")
	if p.Link != "" && !strings.Contains(text, p.Link) {
		label := p.LinkText
		if label == "" {
			label = p.Link
		}
		text += "\n\n[" + linkText.Replace(label) + "](<" + p.Link + ">)"
	}
	return strings.TrimSpace(text)
}

const (
	shingle = 4
	// From here on two texts count as the same for search engines. A few new sentences at
	// the top of a long text do not change that.
	twinFrom = 0.8
)

func words(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r) && !unicode.IsMark(r)
	})
}

func shingles(text string) map[string]bool {
	w := words(text)
	n := min(shingle, len(w))
	out := map[string]bool{}
	for i := 0; n > 0 && i+n <= len(w); i++ {
		out[strings.Join(w[i:i+n], " ")] = true
	}
	return out
}

// alike measures how much two texts share, from 0 to 1: groups of four words that both
// contain, divided by all groups.
func alike(a, b string) float64 {
	x, y := shingles(a), shingles(b)
	if len(x) == 0 || len(y) == 0 {
		return 0
	}
	both := 0
	for s := range x {
		if y[s] {
			both++
		}
	}
	return float64(both) / float64(len(x)+len(y)-both)
}

// twins finds versions that are too much alike.
func twins(p Post) []Twin {
	out := []Twin{}
	for i, a := range p.Versions {
		for _, b := range p.Versions[i+1:] {
			if share := alike(compose(p, a.Intro), compose(p, b.Intro)); share >= twinFrom {
				// Rounded down: 100 is only shown when nothing differs.
				out = append(out, Twin{WebsiteA: a.WebsiteID, WebsiteB: b.WebsiteID, Percent: int(math.Floor(share * 100))})
			}
		}
	}
	return out
}
