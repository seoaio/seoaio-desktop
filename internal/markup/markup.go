// Package markup turns the Markdown that the person writes into what a place takes, HTML or
// plain text, and counts a text the way a place counts it.
package markup

import (
	"bytes"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	gmhtml "github.com/yuin/goldmark/renderer/html"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Formats of a text.
const (
	Plain    = "plain"
	Markdown = "markdown"
	HTMLText = "html"
)

// The person's own HTML stays as it is, and a line break in the text is a line break in the
// post: the person wrote it so.
var markdown = goldmark.New(goldmark.WithExtensions(extension.GFM), goldmark.WithRendererOptions(gmhtml.WithUnsafe(), gmhtml.WithHardWraps()))

// HTML renders Markdown.
func HTML(text string) (string, error) {
	var b bytes.Buffer
	if err := markdown.Convert([]byte(text), &b); err != nil {
		return "", fmt.Errorf("render text: %w", err)
	}
	return strings.TrimSpace(b.String()), nil
}

// To turns Markdown into the format of a place.
func To(format, text string) (string, error) {
	switch format {
	case HTMLText:
		return HTML(text)
	case Plain:
		h, err := HTML(text)
		if err != nil {
			return "", err
		}
		return Text(h), nil
	}
	return strings.TrimSpace(text), nil
}

// Count is the length of a text as a place counts it: the visible text of HTML, every
// character of the rest.
func Count(format, text string) int {
	if format == HTMLText {
		text = Text(text)
	}
	return utf8.RuneCountInString(text)
}

// blocks end a line of the text.
var blocks = map[atom.Atom]bool{
	atom.P: true, atom.Div: true, atom.H1: true, atom.H2: true, atom.H3: true, atom.H4: true, atom.H5: true, atom.H6: true,
	atom.Ul: true, atom.Ol: true, atom.Blockquote: true, atom.Pre: true, atom.Table: true, atom.Tr: true, atom.Hr: true,
	atom.Figure: true, atom.Section: true, atom.Article: true, atom.Aside: true,
}

// Text is what a reader sees of HTML: paragraphs apart, list items in lines of their own, the
// address of a link after its words when they differ. Scripts and styles are no text.
func Text(h string) string {
	root, err := html.Parse(strings.NewReader("<body>" + h))
	if err != nil {
		return strings.TrimSpace(h)
	}
	var b strings.Builder
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		switch {
		case n.Type == html.TextNode:
			// Line breaks between tags only lay out the HTML.
			if strings.TrimSpace(n.Data) != "" || !strings.Contains(n.Data, "\n") {
				b.WriteString(n.Data)
			}
			return
		case n.Type != html.ElementNode && n.Type != html.DocumentNode:
			return
		}
		switch n.DataAtom {
		case atom.Script, atom.Style, atom.Template, atom.Head:
			return
		case atom.Br:
			b.WriteString("\n")
			return
		case atom.Img:
			for _, a := range n.Attr {
				if a.Key == "alt" {
					b.WriteString(a.Val)
				}
			}
			return
		case atom.Li:
			b.WriteString("\n- ")
		}
		if blocks[n.DataAtom] {
			b.WriteString("\n\n")
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
		if n.DataAtom == atom.A {
			if href := attr(n, "href"); strings.HasPrefix(href, "http") && !strings.Contains(inner(n), href) {
				b.WriteString(" (" + href + ")")
			}
		}
		if blocks[n.DataAtom] {
			b.WriteString("\n\n")
		}
	}
	walk(root)
	return tidy(b.String())
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func inner(n *html.Node) string {
	var b strings.Builder
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}

// tidy keeps one empty line between paragraphs and no spaces at the ends of lines.
func tidy(s string) string {
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	empty := true
	for _, l := range lines {
		l = strings.TrimRight(l, " \t")
		if strings.TrimSpace(l) == "" {
			if !empty {
				out = append(out, "")
			}
			empty = true
			continue
		}
		out = append(out, l)
		empty = false
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}
