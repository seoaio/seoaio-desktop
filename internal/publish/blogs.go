package publish

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/secret"
)

// Blogs and developer sites that take a key from their settings, and WriteFreely, which swaps
// a password for one.

// DEV (Forem API v1).

func devtoHeader(a Access) map[string]string {
	return map[string]string{"api-key": a.Key.Reveal(), "Accept": "application/vnd.forem.api-v1+json"}
}

func devtoSignIn(ctx context.Context, c *http.Client, a Access, _ SignIn) (Identity, error) {
	var me struct {
		Username string `json:"username"`
	}
	err := get(ctx, c, a.Base+"/api/users/me", devtoHeader(a), &me)
	return Identity{Name: me.Username}, err
}

func devtoSend(ctx context.Context, c *http.Client, a Access, s Submission) (Result, error) {
	article := map[string]any{"title": s.Title, "body_markdown": s.Body, "published": true}
	if len(s.Tags) > 0 {
		article["tags"] = strings.Join(s.Tags, ",")
	}
	var out struct {
		URL string `json:"url"`
	}
	err := postJSON(ctx, c, a.Base+"/api/articles", devtoHeader(a), map[string]any{"article": article}, &out)
	return Result{URL: out.URL}, err
}

// Hashnode (GraphQL). Since May 2026 its API works only for publications on its Pro plan.

func hashnode(ctx context.Context, c *http.Client, a Access, query string, variables map[string]any, out any) error {
	var res struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Message    string `json:"message"`
			Extensions struct {
				Code string `json:"code"`
			} `json:"extensions"`
		} `json:"errors"`
	}
	in := map[string]any{"query": query, "variables": variables}
	if err := postJSON(ctx, c, a.Base+"/", map[string]string{"Authorization": a.Key.Reveal()}, in, &res); err != nil {
		return err
	}
	if len(res.Errors) > 0 {
		if res.Errors[0].Extensions.Code == "UNAUTHENTICATED" {
			return fault.New("publish.sign_in")
		}
		return fault.New("publish.refused", res.Errors[0].Extensions.Code, clip(res.Errors[0].Message, maxWords))
	}
	return decode(res.Data, out)
}

func hashnodeSignIn(ctx context.Context, c *http.Client, a Access, _ SignIn) (Identity, error) {
	var out struct {
		Me struct {
			Username     string `json:"username"`
			Publications struct {
				Edges []struct {
					Node struct {
						ID    string `json:"id"`
						Title string `json:"title"`
					} `json:"node"`
				} `json:"edges"`
			} `json:"publications"`
		} `json:"me"`
	}
	const query = `query { me { username publications(first: 20) { edges { node { id title } } } } }`
	if err := hashnode(ctx, c, a, query, nil, &out); err != nil {
		return Identity{}, err
	}
	me := Identity{Name: out.Me.Username, Targets: []Target{}}
	for _, e := range out.Me.Publications.Edges {
		me.Targets = append(me.Targets, Target{ID: e.Node.ID, Name: e.Node.Title})
	}
	return me, nil
}

func hashnodeSend(ctx context.Context, c *http.Client, a Access, s Submission) (Result, error) {
	input := map[string]any{"publicationId": s.Target.ID, "title": s.Title, "contentMarkdown": s.Body}
	tags := []map[string]string{}
	for _, t := range s.Tags {
		if sl := slug(t); sl != "" {
			tags = append(tags, map[string]string{"slug": sl, "name": t})
		}
	}
	if len(tags) > 0 {
		input["tags"] = tags
	}
	var out struct {
		PublishPost struct {
			Post struct {
				URL string `json:"url"`
			} `json:"post"`
		} `json:"publishPost"`
	}
	const mutation = `mutation Publish($input: PublishPostInput!) { publishPost(input: $input) { post { url } } }`
	err := hashnode(ctx, c, a, mutation, map[string]any{"input": input}, &out)
	return Result{URL: out.PublishPost.Post.URL}, err
}

// Qiita (API v2).

func qiitaSignIn(ctx context.Context, c *http.Client, a Access, _ SignIn) (Identity, error) {
	var me struct {
		ID string `json:"id"`
	}
	err := get(ctx, c, a.Base+"/api/v2/authenticated_user", bearer(a.Key.Reveal()), &me)
	return Identity{Name: me.ID}, err
}

func qiitaSend(ctx context.Context, c *http.Client, a Access, s Submission) (Result, error) {
	tags := []map[string]any{}
	for _, t := range s.Tags {
		tags = append(tags, map[string]any{"name": t, "versions": []string{}})
	}
	in := map[string]any{"title": s.Title, "body": s.Body, "tags": tags, "private": false, "tweet": false}
	var out struct {
		URL string `json:"url"`
	}
	err := postJSON(ctx, c, a.Base+"/api/v2/items", bearer(a.Key.Reveal()), in, &out)
	return Result{URL: out.URL}, err
}

// GitHub Gist.

func gistHeader(a Access) map[string]string {
	h := bearer(a.Key.Reveal())
	h["Accept"], h["X-GitHub-Api-Version"] = "application/vnd.github+json", "2022-11-28"
	return h
}

func gistSignIn(ctx context.Context, c *http.Client, a Access, _ SignIn) (Identity, error) {
	var me struct {
		Login string `json:"login"`
	}
	err := get(ctx, c, a.Base+"/user", gistHeader(a), &me)
	return Identity{Name: me.Login}, err
}

func gistSend(ctx context.Context, c *http.Client, a Access, s Submission) (Result, error) {
	name := or(slug(s.Title), "post") + ".md"
	in := map[string]any{"description": s.Title, "public": true, "files": map[string]any{name: map[string]string{"content": withTitle(s.Title, s.Body)}}}
	var out struct {
		URL string `json:"html_url"`
	}
	err := postJSON(ctx, c, a.Base+"/gists", gistHeader(a), in, &out)
	return Result{URL: out.URL}, err
}

// Micro.blog (Micropub).

func microblogTargets(ctx context.Context, c *http.Client, a Access) ([]Target, error) {
	var cfg struct {
		Destination []struct {
			UID  string `json:"uid"`
			Name string `json:"name"`
		} `json:"destination"`
	}
	if err := get(ctx, c, a.Base+"/micropub?q=config", bearer(a.Key.Reveal()), &cfg); err != nil {
		return nil, err
	}
	out := []Target{}
	for _, d := range cfg.Destination {
		out = append(out, Target{ID: d.UID, Name: or(d.Name, d.UID)})
	}
	return out, nil
}

func microblogSignIn(ctx context.Context, c *http.Client, a Access, _ SignIn) (Identity, error) {
	list, err := microblogTargets(ctx, c, a)
	if err != nil {
		return Identity{}, err
	}
	me := Identity{Name: "Micro.blog", Targets: list}
	if len(list) > 0 {
		me.Name = list[0].Name
	}
	return me, nil
}

func microblogSend(ctx context.Context, c *http.Client, a Access, s Submission) (Result, error) {
	form := url.Values{"h": {"entry"}, "content": {s.Body}}
	if s.Title != "" {
		form.Set("name", s.Title)
	}
	if s.Target.ID != "" {
		form.Set("mp-destination", s.Target.ID)
	}
	ans, err := postForm(ctx, c, a.Base+"/micropub", bearer(a.Key.Reveal()), form, nil)
	return Result{URL: ans.header.Get("Location")}, err
}

// WriteFreely and Write.as: the password is swapped for a key and not kept.

func writefreelyHeader(token string) map[string]string {
	return map[string]string{"Authorization": "Token " + token}
}

func writefreelyBlogs(ctx context.Context, c *http.Client, base, token string) ([]Target, error) {
	var out struct {
		Data []struct {
			Alias string `json:"alias"`
			Title string `json:"title"`
		} `json:"data"`
	}
	if err := get(ctx, c, base+"/api/me/collections", writefreelyHeader(token), &out); err != nil {
		return nil, err
	}
	list := []Target{}
	for _, b := range out.Data {
		list = append(list, Target{ID: b.Alias, Name: or(b.Title, b.Alias), Slug: b.Alias})
	}
	return list, nil
}

func writefreelySignIn(ctx context.Context, c *http.Client, a Access, in SignIn) (Identity, error) {
	var login struct {
		Data struct {
			AccessToken string `json:"access_token"`
			User        struct {
				Username string `json:"username"`
			} `json:"user"`
		} `json:"data"`
	}
	if err := postJSON(ctx, c, a.Base+"/api/auth/login", nil, map[string]string{"alias": in.Username, "pass": in.Password.Reveal()}, &login); err != nil {
		return Identity{}, err
	}
	token := login.Data.AccessToken
	if token == "" {
		return Identity{}, fault.New("publish.bad_answer")
	}
	list, err := writefreelyBlogs(ctx, c, a.Base, token)
	return Identity{Name: or(login.Data.User.Username, in.Username), Key: secret.NewText(token), Targets: list}, err
}

func writefreelyTargets(ctx context.Context, c *http.Client, a Access) ([]Target, error) {
	return writefreelyBlogs(ctx, c, a.Base, a.Key.Reveal())
}

func writefreelySend(ctx context.Context, c *http.Client, a Access, s Submission) (Result, error) {
	in := map[string]string{"body": s.Body, "title": s.Title}
	if l := language(s.Language); l != "" {
		in["lang"] = l
	}
	var out struct {
		Data struct {
			Slug       string `json:"slug"`
			URL        string `json:"url"`
			Collection struct {
				URL string `json:"url"`
			} `json:"collection"`
		} `json:"data"`
	}
	address := a.Base + "/api/collections/" + url.PathEscape(s.Target.ID) + "/posts"
	if err := postJSON(ctx, c, address, writefreelyHeader(a.Key.Reveal()), in, &out); err != nil {
		return Result{}, err
	}
	if out.Data.URL == "" && out.Data.Collection.URL != "" && out.Data.Slug != "" {
		out.Data.URL = strings.TrimRight(out.Data.Collection.URL, "/") + "/" + out.Data.Slug
	}
	return Result{URL: out.Data.URL}, nil
}
