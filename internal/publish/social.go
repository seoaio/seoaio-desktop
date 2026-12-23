package publish

import (
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/guard"
	"seoaio/desktop/internal/secret"
)

// before turns an unclear answer to a step before the post into a plain refusal: nothing was
// posted yet.
func before(err error) error {
	if errors.Is(err, ErrUnsure) {
		return fault.New("publish.not_sent")
	}
	return err
}

// Mastodon: a key from Settings > Development of the server.

func mastodonSignIn(ctx context.Context, c *http.Client, a Access, _ SignIn) (Identity, error) {
	var me struct {
		Acct string `json:"acct"`
	}
	if err := get(ctx, c, a.Base+"/api/v1/accounts/verify_credentials", bearer(a.Key.Reveal()), &me); err != nil {
		return Identity{}, err
	}
	return Identity{Name: "@" + me.Acct}, nil
}

func mastodonSend(ctx context.Context, c *http.Client, a Access, s Submission) (Result, error) {
	h := bearer(a.Key.Reveal())
	// The server keeps the key for an hour: the same request does not post twice.
	h["Idempotency-Key"] = rand.Text()
	in := map[string]string{"status": s.Body, "visibility": "public"}
	if l := language(s.Language); l != "" {
		in["language"] = l
	}
	var out struct {
		URL string `json:"url"`
		URI string `json:"uri"`
	}
	err := postJSON(ctx, c, a.Base+"/api/v1/statuses", h, in, &out)
	return Result{URL: or(out.URL, out.URI)}, err
}

// Bluesky: an app password, kept, to sign in for each post. A session lasts two hours.

type blueskySession struct {
	AccessJwt string `json:"accessJwt"`
	Did       string `json:"did"`
	Handle    string `json:"handle"`
	DidDoc    struct {
		Service []struct {
			ID              string `json:"id"`
			ServiceEndpoint string `json:"serviceEndpoint"`
		} `json:"service"`
	} `json:"didDoc"`
}

func blueskyLogin(ctx context.Context, c *http.Client, base, id string, password secret.Text) (blueskySession, error) {
	var s blueskySession
	in := map[string]string{"identifier": id, "password": password.Reveal()}
	if err := postJSON(ctx, c, base+"/xrpc/com.atproto.server.createSession", nil, in, &s); err != nil {
		return blueskySession{}, err
	}
	if s.AccessJwt == "" || s.Did == "" {
		return blueskySession{}, fault.New("publish.bad_answer")
	}
	return s, nil
}

// pds is the server that keeps the person's posts, as their identity says.
func (s blueskySession) pds(fallback string) string {
	for _, svc := range s.DidDoc.Service {
		if strings.HasSuffix(svc.ID, "#atproto_pds") {
			if u, err := guard.ParseURL(svc.ServiceEndpoint); err == nil && u.Scheme == "https" {
				return strings.TrimRight(svc.ServiceEndpoint, "/")
			}
		}
	}
	return fallback
}

func blueskySignIn(ctx context.Context, c *http.Client, a Access, in SignIn) (Identity, error) {
	s, err := blueskyLogin(ctx, c, a.Base, in.Username, in.Password)
	if err != nil {
		return Identity{}, err
	}
	return Identity{Name: s.Handle, Key: in.Password}, nil
}

// links are web addresses in a text. Bluesky shows them as links only when told where they are.
var links = regexp.MustCompile(`https?://[^\s<>"]+`)

// facets marks the links of a text, in bytes, as Bluesky wants.
func facets(text string) []map[string]any {
	out := []map[string]any{}
	for _, m := range links.FindAllStringIndex(text, -1) {
		start, end := m[0], m[1]
		for end > start && strings.ContainsRune(".,;:!?)]}'", rune(text[end-1])) {
			end--
		}
		out = append(out, map[string]any{
			"index":    map[string]int{"byteStart": start, "byteEnd": end},
			"features": []map[string]string{{"$type": "app.bsky.richtext.facet#link", "uri": text[start:end]}},
		})
	}
	return out
}

func blueskySend(ctx context.Context, c *http.Client, a Access, s Submission) (Result, error) {
	session, err := blueskyLogin(ctx, c, a.Base, a.Account.Name, a.Key)
	if err != nil {
		return Result{}, before(err)
	}
	record := map[string]any{
		"$type": "app.bsky.feed.post", "text": s.Body, "createdAt": time.Now().UTC().Format(time.RFC3339), "facets": facets(s.Body),
	}
	if l := language(s.Language); l != "" {
		record["langs"] = []string{l}
	}
	in := map[string]any{"repo": session.Did, "collection": "app.bsky.feed.post", "record": record}
	var out struct {
		URI string `json:"uri"`
	}
	if err := postJSON(ctx, c, session.pds(a.Base)+"/xrpc/com.atproto.repo.createRecord", bearer(session.AccessJwt), in, &out); err != nil {
		return Result{}, err
	}
	rkey := out.URI[strings.LastIndex(out.URI, "/")+1:]
	if rkey == "" {
		return Result{}, nil
	}
	return Result{URL: "https://bsky.app/profile/" + or(session.Handle, session.Did) + "/post/" + rkey}, nil
}

// Lemmy (API v3): the password is swapped for a key that lasts until the person signs out.

func lemmyHeader(a Access) map[string]string { return bearer(a.Key.Reveal()) }

// lemmyFollows lists the communities the person follows: where a post of theirs belongs.
func lemmyFollows(ctx context.Context, c *http.Client, base, key string) (string, []Target, error) {
	var site struct {
		MyUser struct {
			LocalUserView struct {
				Person struct {
					Name string `json:"name"`
				} `json:"person"`
			} `json:"local_user_view"`
			Follows []struct {
				Community struct {
					ID    int    `json:"id"`
					Name  string `json:"name"`
					Title string `json:"title"`
				} `json:"community"`
			} `json:"follows"`
		} `json:"my_user"`
	}
	if err := get(ctx, c, base+"/api/v3/site", bearer(key), &site); err != nil {
		return "", nil, err
	}
	list := []Target{}
	for _, f := range site.MyUser.Follows {
		list = append(list, Target{ID: strconv.Itoa(f.Community.ID), Name: or(f.Community.Title, f.Community.Name), Slug: f.Community.Name})
	}
	return site.MyUser.LocalUserView.Person.Name, list, nil
}

func lemmySignIn(ctx context.Context, c *http.Client, a Access, in SignIn) (Identity, error) {
	var login struct {
		Jwt string `json:"jwt"`
	}
	if err := postJSON(ctx, c, a.Base+"/api/v3/user/login", nil, map[string]string{"username_or_email": in.Username, "password": in.Password.Reveal()}, &login); err != nil {
		return Identity{}, err
	}
	if login.Jwt == "" {
		return Identity{}, fault.New("publish.sign_in") // the e-mail address is not confirmed yet, or the account waits for approval
	}
	name, list, err := lemmyFollows(ctx, c, a.Base, login.Jwt)
	return Identity{Name: or(name, in.Username), Key: secret.NewText(login.Jwt), Targets: list}, err
}

func lemmyTargets(ctx context.Context, c *http.Client, a Access) ([]Target, error) {
	_, list, err := lemmyFollows(ctx, c, a.Base, a.Key.Reveal())
	return list, err
}

func lemmySend(ctx context.Context, c *http.Client, a Access, s Submission) (Result, error) {
	community, err := strconv.Atoi(s.Target.ID)
	if err != nil {
		return Result{}, fault.New("publish.unknown_target")
	}
	var out struct {
		PostView struct {
			Post struct {
				ID   int    `json:"id"`
				ApID string `json:"ap_id"`
			} `json:"post"`
		} `json:"post_view"`
	}
	in := map[string]any{"name": s.Title, "community_id": community, "body": s.Body}
	if err := postJSON(ctx, c, a.Base+"/api/v3/post", lemmyHeader(a), in, &out); err != nil {
		return Result{}, err
	}
	p := out.PostView.Post
	if p.ApID == "" && p.ID > 0 {
		p.ApID = a.Base + "/post/" + strconv.Itoa(p.ID)
	}
	return Result{URL: p.ApID}, nil
}
