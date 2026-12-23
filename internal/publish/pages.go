package publish

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/guard"
	"seoaio/desktop/internal/secret"
)

// Pages that anyone can make: Telegraph, with an account the app makes, and Markdrop, Rentry
// and BrewPage without one. A page without an account can be changed later only with the
// code the place gives once; the app keeps it with the post.

// Telegraph answers every call with 200 and says in the body whether it worked.
func telegraph(ctx context.Context, c *http.Client, address string, in, out any) error {
	var res struct {
		OK     bool            `json:"ok"`
		Error  string          `json:"error"`
		Result json.RawMessage `json:"result"`
	}
	if err := postJSON(ctx, c, address, nil, in, &res); err != nil {
		return err
	}
	if !res.OK {
		if strings.Contains(res.Error, "ACCESS_TOKEN") {
			return fault.New("publish.sign_in")
		}
		return fault.New("publish.refused", "200", clip(res.Error, maxWords))
	}
	return decode(res.Result, out)
}

func telegraphSignIn(ctx context.Context, c *http.Client, a Access, in SignIn) (Identity, error) {
	var out struct {
		AccessToken string `json:"access_token"`
		AuthorName  string `json:"author_name"`
	}
	name := map[string]string{"short_name": clip(in.Username, 32), "author_name": clip(in.Username, 128)}
	if err := telegraph(ctx, c, a.Base+"/createAccount", name, &out); err != nil {
		return Identity{}, err
	}
	if out.AccessToken == "" {
		return Identity{}, fault.New("publish.bad_answer")
	}
	return Identity{Name: or(out.AuthorName, in.Username), Key: secret.NewText(out.AccessToken)}, nil
}

// maxPage is what Telegraph takes for the content of a page.
const maxPage = 64 << 10

func telegraphSend(ctx context.Context, c *http.Client, a Access, s Submission) (Result, error) {
	content := nodes(s.Body)
	raw, err := json.Marshal(content)
	if err != nil {
		return Result{}, err
	}
	if len(raw) > maxPage {
		return Result{}, fault.New("publish.too_big")
	}
	in := map[string]any{"access_token": a.Key.Reveal(), "title": s.Title, "author_name": a.Account.Name, "content": content}
	var out struct {
		URL string `json:"url"`
	}
	if err := telegraph(ctx, c, a.Base+"/createPage", in, &out); err != nil {
		if fault.CodeOf(err) == "publish.bad_answer" {
			return Result{}, unsure(err)
		}
		return Result{}, err
	}
	return Result{URL: out.URL}, nil
}

// Telegraph takes few tags and only two attributes. Other headings become the ones it has;
// other tags give way to their content.
var (
	telegraphTags = map[atom.Atom]bool{
		atom.A: true, atom.Aside: true, atom.B: true, atom.Blockquote: true, atom.Br: true, atom.Code: true, atom.Em: true,
		atom.Figcaption: true, atom.Figure: true, atom.H3: true, atom.H4: true, atom.Hr: true, atom.I: true, atom.Img: true,
		atom.Li: true, atom.Ol: true, atom.P: true, atom.Pre: true, atom.S: true, atom.Strong: true, atom.U: true, atom.Ul: true,
	}
	telegraphAs   = map[atom.Atom]atom.Atom{atom.H1: atom.H3, atom.H2: atom.H3, atom.H5: atom.H4, atom.H6: atom.H4, atom.Del: atom.S, atom.Strike: atom.S}
	telegraphNone = map[atom.Atom]bool{atom.Script: true, atom.Style: true, atom.Iframe: true, atom.Video: true, atom.Object: true, atom.Template: true}
)

// nodes turns HTML into the content of a Telegraph page.
func nodes(h string) []any {
	root, err := html.Parse(strings.NewReader("<body>" + h))
	if err != nil {
		return []any{h}
	}
	var body *html.Node
	var find func(n *html.Node)
	find = func(n *html.Node) {
		if n.DataAtom == atom.Body && body == nil {
			body = n
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			find(c)
		}
	}
	find(root)
	if body == nil {
		return []any{}
	}
	return children(body)
}

func children(n *html.Node) []any {
	out := []any{}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		out = append(out, node(c)...)
	}
	return out
}

func node(n *html.Node) []any {
	switch {
	case n.Type == html.TextNode:
		if strings.TrimSpace(n.Data) == "" && strings.Contains(n.Data, "\n") {
			return nil
		}
		return []any{n.Data}
	case n.Type != html.ElementNode || telegraphNone[n.DataAtom]:
		return nil
	}
	tag := n.DataAtom
	if as, ok := telegraphAs[tag]; ok {
		tag = as
	}
	if !telegraphTags[tag] {
		return children(n)
	}
	el := map[string]any{"tag": tag.String()}
	attrs := map[string]string{}
	for _, at := range n.Attr {
		if at.Key == "href" || at.Key == "src" {
			if _, err := guard.ParseURL(at.Val); err == nil {
				attrs[at.Key] = at.Val
			}
		}
	}
	if len(attrs) > 0 {
		el["attrs"] = attrs
	}
	if kids := children(n); len(kids) > 0 {
		el["children"] = kids
	}
	return []any{el}
}

// Markdrop: the page and a secret to change it.

func markdropSend(ctx context.Context, c *http.Client, a Access, s Submission) (Result, error) {
	var out struct {
		URL        string `json:"url"`
		EditSecret string `json:"edit_secret"`
		ExpiresAt  string `json:"expires_at"`
	}
	in := map[string]string{"title": s.Title, "content": s.Body}
	err := postJSON(ctx, c, a.Base+"/api/v1/documents", nil, in, &out)
	return Result{URL: out.URL, Note: out.EditSecret, Expires: day(out.ExpiresAt)}, err
}

// Rentry answers 200 and says in the body whether it worked.

func rentrySend(ctx context.Context, c *http.Client, a Access, s Submission) (Result, error) {
	var out struct {
		Status   string `json:"status"`
		URL      string `json:"url"`
		EditCode string `json:"edit_code"`
		Content  any    `json:"content"`
		Errors   any    `json:"errors"`
	}
	if _, err := postForm(ctx, c, a.Base+"/api/new", nil, url.Values{"text": {withTitle(s.Title, s.Body)}}, &out); err != nil {
		return Result{}, err
	}
	switch out.Status {
	case "200":
		return Result{URL: out.URL, Note: out.EditCode}, nil
	case "429":
		return Result{}, fault.New("publish.slow_down")
	}
	why := strings.TrimSpace(message(out.Content, 0) + " " + message(out.Errors, 0))
	return Result{}, fault.New("publish.refused", out.Status, clip(why, maxWords))
}

// BrewPage keeps a page for at most 30 days without an account. Public pages are listed and
// found by search engines.

func brewpageSend(ctx context.Context, c *http.Client, a Access, s Submission) (Result, error) {
	var out struct {
		Link       string `json:"link"`
		OwnerToken string `json:"ownerToken"`
		ExpiresAt  string `json:"expiresAt"`
	}
	in := map[string]string{"content": withTitle(s.Title, s.Body), "format": "markdown", "filename": or(slug(s.Title), "post") + ".md"}
	err := postJSON(ctx, c, a.Base+"/api/html?ns=public&ttl=30&format=markdown", nil, in, &out)
	return Result{URL: out.Link, Note: out.OwnerToken, Expires: day(out.ExpiresAt)}, err
}

// day is the date part of a time that a place gave.
func day(t string) string {
	if len(t) >= 10 {
		return t[:10]
	}
	return ""
}
