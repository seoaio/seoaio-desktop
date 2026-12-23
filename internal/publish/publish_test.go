package publish

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"seoaio/desktop/internal/confirm"
	"seoaio/desktop/internal/directory"
	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/post"
	"seoaio/desktop/internal/secret/secrettest"
	"seoaio/desktop/internal/seoaio"
	"seoaio/desktop/internal/store/storetest"
)

// seen is one request that a place got.
type seen struct {
	Method string
	Path   string
	Query  url.Values
	Header http.Header
	Body   string
}

// places is one server for every kind: the kind is the first part of the path.
type places struct {
	mu   sync.Mutex
	got  []seen
	fail map[string]int // path: the status of the next answer
}

func (p *places) last(path string) seen {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := len(p.got) - 1; i >= 0; i-- {
		if p.got[i].Path == path {
			return p.got[i]
		}
	}
	return seen{}
}

func (p *places) count(method string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := 0
	for _, s := range p.got {
		if s.Method == method {
			n++
		}
	}
	return n
}

func (p *places) failNext(path string, status int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.fail[path] = status
}

// answers of the places, as their documentation shows them.
var answers = map[string]string{
	"/discourse/session/current.json": `{"current_user":{"id":1,"username":"lan"}}`,
	"/discourse/categories.json": `{"category_list":{"can_create_topic":true,"categories":[
		{"id":5,"name":"Showcase","slug":"showcase","permission":1,"subcategory_list":[{"id":7,"name":"Tools","slug":"tools","permission":1}]},
		{"id":6,"name":"Announcements","slug":"announcements","permission":3}]}}`,
	"/discourse/posts.json":                          `{"id":1,"topic_id":42,"topic_slug":"pha-v60-tai-nha","post_number":1}`,
	"/writefreely/api/auth/login":                    `{"code":200,"data":{"access_token":"wf-token","user":{"username":"lan"}}}`,
	"/writefreely/api/me/collections":                `{"code":200,"data":[{"alias":"lan","title":"Sổ tay của Lan"}]}`,
	"/writefreely/api/collections/lan/posts":         `{"code":201,"data":{"id":"x1","slug":"pha-v60","collection":{"alias":"lan","url":"https://write.as/lan/"}}}`,
	"/devto/api/users/me":                            `{"id":1,"username":"lan"}`,
	"/devto/api/articles":                            `{"id":1,"slug":"pha-v60","url":"https://dev.to/lan/pha-v60"}`,
	"/bluesky/xrpc/com.atproto.server.createSession": `{"accessJwt":"jwt-1","refreshJwt":"r","did":"did:plc:abc","handle":"lan.bsky.social"}`,
	"/bluesky/xrpc/com.atproto.repo.createRecord":    `{"uri":"at://did:plc:abc/app.bsky.feed.post/3kxyz","cid":"c1"}`,
	"/tumblr/v2/user/info": `{"meta":{"status":200},"response":{"user":{"name":"lan","blogs":[
		{"name":"lan-notes","title":"Ghi chép","primary":false},{"name":"lan-blog","title":"Blog của Lan","primary":true}]}}}`,
	"/tumblr/v2/blog/lan-blog/post":                `{"meta":{"status":201},"response":{"id":123456789012345678,"id_string":"123456789012345678"}}`,
	"/qiita/api/v2/authenticated_user":             `{"id":"lan","items_count":3}`,
	"/qiita/api/v2/items":                          `{"id":"abc","url":"https://qiita.com/lan/items/abc"}`,
	"/gist/user":                                   `{"login":"lan"}`,
	"/gist/gists":                                  `{"id":"g1","html_url":"https://gist.github.com/lan/g1"}`,
	"/mastodon/api/v1/accounts/verify_credentials": `{"id":"1","username":"lan","acct":"lan"}`,
	"/mastodon/api/v1/statuses":                    `{"id":"9","uri":"https://mastodon.social/users/lan/statuses/9","url":"https://mastodon.social/@lan/9"}`,
	"/lemmy/api/v3/user/login":                     `{"jwt":"lemmy-jwt","registration_created":false,"verify_email_sent":false}`,
	"/lemmy/api/v3/site": `{"my_user":{"local_user_view":{"person":{"name":"lan"}},
		"follows":[{"community":{"id":9,"name":"coffee","title":"Cà phê"}}]}}`,
	"/lemmy/api/v3/post":         `{"post_view":{"post":{"id":77,"ap_id":"https://lemmy.world/post/77"}}}`,
	"/telegraph/createAccount":   `{"ok":true,"result":{"short_name":"Lan","author_name":"Lan","access_token":"tg-token"}}`,
	"/telegraph/createPage":      `{"ok":true,"result":{"path":"Pha-V60-12-23","url":"https://telegra.ph/Pha-V60-12-23"}}`,
	"/markdrop/api/v1/documents": `{"slug":"pha","url":"https://markdrop.in/pha","edit_secret":"sk_1","expires_at":null}`,
	"/rentry/api/new":            `{"status":"200","content":"OK","url":"https://rentry.co/pha","url_short":"pha","edit_code":"e-1"}`,
	"/brewpage/api/html":         `{"id":"aB3","link":"https://brewpage.app/public/aB3","ownerToken":"own-1","expiresAt":"2027-01-22T03:00:00Z"}`,
}

// keys are what each place expects in its requests after connecting.
var keys = map[string][2]string{
	"discourse": {"User-Api-Key", "discourse-key"}, "writefreely": {"Authorization", "Token wf-token"}, "devto": {"Api-Key", "dev-key"},
	"hashnode": {"Authorization", "hn-key"}, "qiita": {"Authorization", "Bearer q-key"}, "gist": {"Authorization", "Bearer gh-key"},
	"mastodon": {"Authorization", "Bearer m-key"}, "lemmy": {"Authorization", "Bearer lemmy-jwt"}, "microblog": {"Authorization", "Bearer mb-key"},
}

func (p *places) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	p.mu.Lock()
	p.got = append(p.got, seen{Method: r.Method, Path: r.URL.Path, Query: r.URL.Query(), Header: r.Header.Clone(), Body: string(body)})
	status, failing := p.fail[r.URL.Path]
	delete(p.fail, r.URL.Path)
	p.mu.Unlock()
	kind := strings.SplitN(strings.TrimPrefix(r.URL.Path, "/"), "/", 2)[0]
	if k, ok := keys[kind]; ok && !strings.HasSuffix(r.URL.Path, "/login") && r.Header.Get(k[0]) != k[1] {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if failing {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"errors":["Title has already been used"]}`))
		return
	}
	switch {
	case r.URL.Path == "/hashnode/" && strings.Contains(string(body), "publishPost"):
		_, _ = w.Write([]byte(`{"data":{"publishPost":{"post":{"url":"https://lan.hashnode.dev/pha-v60"}}}}`))
	case r.URL.Path == "/hashnode/":
		_, _ = w.Write([]byte(`{"data":{"me":{"username":"lan","publications":{"edges":[{"node":{"id":"pub1","title":"Lan viết"}}]}}}}`))
	case r.URL.Path == "/microblog/micropub" && r.Method == http.MethodGet:
		_, _ = w.Write([]byte(`{"destination":[{"uid":"https://lan.micro.blog/","name":"lan.micro.blog"}]}`))
	case r.URL.Path == "/microblog/micropub":
		w.Header().Set("Location", "https://lan.micro.blog/2026/12/23/pha-v60.html")
		w.WriteHeader(http.StatusAccepted)
	case strings.HasPrefix(r.URL.Path, "/tumblr/") && !strings.HasPrefix(r.Header.Get("Authorization"), `OAuth oauth_consumer_key="ck"`):
		w.WriteHeader(http.StatusUnauthorized)
	default:
		a, ok := answers[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		if r.Method == http.MethodPost && !strings.Contains(r.URL.Path, "login") && !strings.Contains(r.URL.Path, "Session") && !strings.Contains(r.URL.Path, "Account") {
			w.WriteHeader(http.StatusCreated)
		}
		_, _ = w.Write([]byte(a))
	}
}

type texts struct {
	mu     sync.Mutex
	drafts map[string]seoaio.Draft
}

func (x *texts) Site(context.Context) (seoaio.Site, error) { return seoaio.Site{ID: "s1"}, nil }

func (x *texts) Draft(_ context.Context, directoryID, postID string) (seoaio.Draft, error) {
	x.mu.Lock()
	defer x.mu.Unlock()
	d, ok := x.drafts[directoryID+"/"+postID]
	if !ok {
		return seoaio.Draft{}, fault.New("draft.not_found")
	}
	return d, nil
}

func (x *texts) set(directoryID string, d seoaio.Draft) {
	x.mu.Lock()
	defer x.mu.Unlock()
	d.DirectoryID, d.PostID, d.SiteID, d.State = directoryID, "p1", "s1", seoaio.Written
	x.drafts[directoryID+"/p1"] = d
}

type catalog map[string]directory.Directory

func (c catalog) Find(_ context.Context, id string) (directory.Directory, error) {
	d, ok := c[id]
	if !ok {
		return directory.Directory{}, fault.New("directory.not_found")
	}
	return d, nil
}

type writings map[string]post.Post

func (w writings) Get(_ context.Context, id string) (post.Post, error) {
	p, ok := w[id]
	if !ok {
		return post.Post{}, fault.New("post.not_found")
	}
	return p, nil
}

type marks struct {
	mu   sync.Mutex
	list map[string]directory.Mark
}

func (m *marks) Mark(_ context.Context, siteID, directoryID string) (directory.Mark, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if mark, ok := m.list[siteID+"/"+directoryID]; ok {
		return mark, nil
	}
	return directory.Mark{State: directory.ToDo}, nil
}

func (m *marks) SaveMark(_ context.Context, siteID, directoryID string, mark directory.Mark) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.list[siteID+"/"+directoryID] = mark
	return nil
}

type world struct {
	svc    *Service
	places *places
	texts  *texts
	marks  *marks
	vault  *secrettest.Vault
	now    time.Time
}

// formats of the places in the catalog.
var formats = map[string]directory.Format{
	"bluesky": "plain", "mastodon": "plain", "tumblr": "html", "telegraph": "html",
}

func newWorld(t *testing.T) *world {
	t.Helper()
	db, _ := storetest.Open(t)
	_, err := db.Exec(`INSERT INTO post (id, site_id, title, body, link, link_text, tags, created_at, updated_at) VALUES
		('p1', 's1', 'Pha V60 tại nhà', 'Công thức.', 'https://doigio.vn/v60', '', '["cà phê","V60 Drip","cà phê"]', 1, 1)`)
	require.NoError(t, err)
	p := &places{fail: map[string]int{}}
	srv := httptest.NewServer(p)
	t.Cleanup(srv.Close)
	u, err := url.Parse(srv.URL)
	require.NoError(t, err)
	list := catalog{"plain-site": {ID: "plain-site", Name: "Thư mục thường", URL: "https://example.org/"}}
	for _, s := range specs {
		format := formats[s.Kind]
		if format == "" {
			format = "markdown"
		}
		list[s.Kind] = directory.Directory{ID: s.Kind, Name: s.Name, URL: "https://" + s.Kind + ".example/new?category=tools", Publisher: s.Kind, Format: format, Language: "vi"}
	}
	w := &world{places: p, texts: &texts{drafts: map[string]seoaio.Draft{}}, marks: &marks{list: map[string]directory.Mark{}}, vault: &secrettest.Vault{}, now: time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)}
	w.svc = &Service{
		DB: db, Vault: w.vault, Remote: Client{Local: []string{u.Host}}, Desk: confirm.NewDesk(), Places: list, Drafts: w.texts,
		Posts: writings{"p1": {ID: "p1", SiteID: "s1", Title: "Pha V60 tại nhà", Tags: []string{"cà phê", "V60 Drip", "cà phê"}}},
		Marks: w.marks, Now: func() time.Time { return w.now },
		Base: func(s Spec, _ directory.Directory) string { return srv.URL + "/" + s.Kind },
	}
	return w
}

const title = "Pha V60 tại nhà cho người mới"

// text gives each place a text in its format.
func (w *world) text(kind string) {
	switch formats[kind] {
	case "plain":
		w.texts.set(kind, seoaio.Draft{Format: "plain", Body: "Pha V60 với tỉ lệ 1:15. Xem https://doigio.vn/v60."})
	case "html":
		w.texts.set(kind, seoaio.Draft{Format: "html", Title: title, Body: "<h1>V60</h1><p>Tỉ lệ <b>1:15</b>, xem <a href=\"https://doigio.vn/v60\">hướng dẫn</a>.</p><script>x()</script>"})
	default:
		w.texts.set(kind, seoaio.Draft{Format: "markdown", Title: title, Body: "Tỉ lệ **1:15**, xem [hướng dẫn](https://doigio.vn/v60)."})
	}
}

// discourse lets the app post on the forum, as the person would in the browser.
func (w *world) discourse(t *testing.T, nonce func(string) string) error {
	t.Helper()
	address, err := w.svc.Ask(t.Context(), "discourse")
	require.NoError(t, err)
	u, err := url.Parse(address)
	require.NoError(t, err)
	q := u.Query()
	require.Equal(t, "/discourse/user-api-key/new", u.Path)
	require.Equal(t, []string{"SEOAIO Desktop", "write", "oaep"}, []string{q.Get("application_name"), q.Get("scopes"), q.Get("padding")})
	block, _ := pem.Decode([]byte(q.Get("public_key")))
	require.NotNil(t, block)
	key, err := x509.ParsePKIXPublicKey(block.Bytes)
	require.NoError(t, err)
	payload, err := json.Marshal(map[string]any{"key": "discourse-key", "nonce": nonce(q.Get("nonce")), "push": false, "api": 4})
	require.NoError(t, err)
	locked, err := rsa.EncryptOAEP(sha1.New(), rand.Reader, key.(*rsa.PublicKey), payload, nil)
	require.NoError(t, err)
	// The forum breaks the text into lines of 60 characters.
	text := base64.StdEncoding.EncodeToString(locked)
	var lines []string
	for len(text) > 60 {
		lines, text = append(lines, text[:60]), text[60:]
	}
	_, err = w.svc.Connect(t.Context(), "discourse", Credentials{Secret: "\n" + strings.Join(append(lines, text), "\n") + "\n"})
	return err
}

var credentials = map[string]Credentials{
	"writefreely": {Username: "lan", Secret: "wf-password"}, "devto": {Secret: "dev-key"}, "hashnode": {Secret: "hn-key"},
	"bluesky": {Username: "lan.bsky.social", Secret: "app-password"}, "tumblr": {AppKey: "ck", AppSecret: "tumblr-app-secret", Username: "tok", Secret: "tumblr-token-secret"},
	"qiita": {Secret: "q-key"}, "gist": {Secret: "gh-key"}, "mastodon": {Secret: "m-key"}, "lemmy": {Username: "lan", Secret: "lemmy-password"},
	"telegraph": {Username: "Lan"}, "microblog": {Secret: "mb-key"},
}

// targets are what the person chooses at each place.
var targets = map[string]string{"discourse": "7", "writefreely": "lan", "hashnode": "pub1", "tumblr": "lan-blog", "lemmy": "9", "microblog": "https://lan.micro.blog/"}

func TestEachPlacePostsWhatThePersonReviewed(t *testing.T) {
	w := newWorld(t)
	ctx := t.Context()
	want := map[string]string{
		"discourse": "/t/pha-v60-tai-nha/42", "writefreely": "https://write.as/lan/pha-v60", "devto": "https://dev.to/lan/pha-v60",
		"hashnode": "https://lan.hashnode.dev/pha-v60", "bluesky": "https://bsky.app/profile/lan.bsky.social/post/3kxyz",
		"tumblr": "https://www.tumblr.com/lan-blog/123456789012345678", "qiita": "https://qiita.com/lan/items/abc",
		"gist": "https://gist.github.com/lan/g1", "mastodon": "https://mastodon.social/@lan/9", "lemmy": "https://lemmy.world/post/77",
		"telegraph": "https://telegra.ph/Pha-V60-12-23", "microblog": "https://lan.micro.blog/2026/12/23/pha-v60.html",
		"markdrop": "https://markdrop.in/pha", "rentry": "https://rentry.co/pha", "brewpage": "https://brewpage.app/public/aB3",
	}
	require.Len(t, want, len(specs))
	for _, spec := range specs {
		t.Run(spec.Kind, func(t *testing.T) {
			w.text(spec.Kind)
			switch spec.Sign {
			case Nobody:
				_, err := w.svc.Connect(ctx, spec.Kind, Credentials{})
				require.Equal(t, "publish.no_account_needed", fault.CodeOf(err))
			case ByBrowser:
				require.NoError(t, w.discourse(t, func(n string) string { return n }))
			default:
				acc, err := w.svc.Connect(ctx, spec.Kind, credentials[spec.Kind])
				require.NoError(t, err)
				require.NotEqual(t, "", acc.Name)
				raw, err := json.Marshal(acc)
				require.NoError(t, err)
				for _, c := range []string{"wf-password", "app-password", "lemmy-password", "tumblr-app-secret", "tumblr-token-secret", "-key\""} {
					require.NotContains(t, string(raw), c, "the account says nothing secret")
				}
			}
			list, err := w.svc.Targets(ctx, spec.Kind)
			require.NoError(t, err)
			if spec.Choice != NoChoice {
				require.Contains(t, list, Target{ID: targets[spec.Kind], Name: list[indexOf(list, targets[spec.Kind])].Name, Slug: list[indexOf(list, targets[spec.Kind])].Slug})
			}

			review, err := w.svc.Review(ctx, spec.Kind, "p1", targets[spec.Kind])
			require.NoError(t, err)
			s := review.Submission
			require.Equal(t, w.svc.Base(spec, directory.Directory{}), s.Endpoint)
			require.Equal(t, targets[spec.Kind], s.Target.ID)
			require.Nil(t, review.Before)
			posts := w.places.count(http.MethodPost)

			pub, err := w.svc.Send(ctx, review.Token, spec.Kind, "p1", targets[spec.Kind])
			require.NoError(t, err)
			require.Equal(t, Sent, pub.State)
			require.True(t, strings.HasSuffix(pub.URL, want[spec.Kind]), pub.URL)
			require.Greater(t, w.places.count(http.MethodPost), posts)
			require.Equal(t, directory.Mark{State: directory.Sent, Day: "2026-12-23", Note: pub.URL}, w.marks.list["s1/"+spec.Kind])

			// The token was good for one post.
			_, err = w.svc.Send(ctx, review.Token, spec.Kind, "p1", targets[spec.Kind])
			require.Equal(t, "confirm.missing", fault.CodeOf(err))
			again, err := w.svc.Review(ctx, spec.Kind, "p1", targets[spec.Kind])
			require.NoError(t, err)
			require.NotNil(t, again.Before)
			require.Equal(t, pub.URL, again.Before.URL)
		})
	}

	// What each place got.
	d := w.places.last("/discourse/posts.json")
	require.JSONEq(t, `{"title":"`+title+`","raw":"Tỉ lệ **1:15**, xem [hướng dẫn](https://doigio.vn/v60).","category":7}`, d.Body)
	require.NotEmpty(t, d.Header.Get("User-Api-Client-Id"))
	require.JSONEq(t, `{"article":{"title":"`+title+`","body_markdown":"Tỉ lệ **1:15**, xem [hướng dẫn](https://doigio.vn/v60).","published":true,"tags":"cph,v60drip"}}`,
		w.places.last("/devto/api/articles").Body)
	require.Equal(t, "application/vnd.forem.api-v1+json", w.places.last("/devto/api/articles").Header.Get("Accept"))
	require.JSONEq(t, `{"title":"`+title+`","body":"Tỉ lệ **1:15**, xem [hướng dẫn](https://doigio.vn/v60).","private":false,"tweet":false,
		"tags":[{"name":"cà-phê","versions":[]},{"name":"V60-Drip","versions":[]}]}`, w.places.last("/qiita/api/v2/items").Body)
	require.Contains(t, w.places.last("/gist/gists").Body, `"public":true`)
	require.Contains(t, w.places.last("/gist/gists").Body, `"pha-v60-t-i-nh-cho-ng-i-m-i.md":{"content":"# `+title)
	require.JSONEq(t, `{"status":"Pha V60 với tỉ lệ 1:15. Xem https://doigio.vn/v60.","visibility":"public","language":"vi"}`, w.places.last("/mastodon/api/v1/statuses").Body)
	require.NotEmpty(t, w.places.last("/mastodon/api/v1/statuses").Header.Get("Idempotency-Key"))
	require.JSONEq(t, `{"name":"`+title+`","community_id":9,"body":"Tỉ lệ **1:15**, xem [hướng dẫn](https://doigio.vn/v60)."}`, w.places.last("/lemmy/api/v3/post").Body)
	require.JSONEq(t, `{"body":"Tỉ lệ **1:15**, xem [hướng dẫn](https://doigio.vn/v60).","title":"`+title+`","lang":"vi"}`, w.places.last("/writefreely/api/collections/lan/posts").Body)

	var record struct {
		Repo   string `json:"repo"`
		Record struct {
			Text   string           `json:"text"`
			Langs  []string         `json:"langs"`
			Facets []map[string]any `json:"facets"`
		} `json:"record"`
	}
	b := w.places.last("/bluesky/xrpc/com.atproto.repo.createRecord")
	require.Equal(t, "Bearer jwt-1", b.Header.Get("Authorization"))
	require.NoError(t, json.Unmarshal([]byte(b.Body), &record))
	require.Equal(t, "did:plc:abc", record.Repo)
	require.Equal(t, []string{"vi"}, record.Record.Langs)
	require.Len(t, record.Record.Facets, 1)
	require.JSONEq(t, `{"password":"app-password","identifier":"lan.bsky.social"}`, w.places.last("/bluesky/xrpc/com.atproto.server.createSession").Body)

	tg := w.places.last("/telegraph/createPage")
	require.JSONEq(t, `{"access_token":"tg-token","title":"`+title+`","author_name":"Lan","content":[{"tag":"h3","children":["V60"]},
		{"tag":"p","children":["Tỉ lệ ",{"tag":"b","children":["1:15"]},", xem ",{"tag":"a","attrs":{"href":"https://doigio.vn/v60"},"children":["hướng dẫn"]},"."]}]}`, tg.Body)

	tu := w.places.last("/tumblr/v2/blog/lan-blog/post")
	form, err := url.ParseQuery(tu.Body)
	require.NoError(t, err)
	require.Equal(t, []string{"text", title, "html", "published", "cà phê,V60 Drip"}, []string{form.Get("type"), form.Get("title"), form.Get("format"), form.Get("state"), form.Get("tags")})
	require.Contains(t, tu.Header.Get("Authorization"), `oauth_token="tok"`)

	mb := w.places.last("/microblog/micropub")
	form, err = url.ParseQuery(mb.Body)
	require.NoError(t, err)
	require.Equal(t, []string{"entry", title, "https://lan.micro.blog/"}, []string{form.Get("h"), form.Get("name"), form.Get("mp-destination")})

	form, err = url.ParseQuery(w.places.last("/rentry/api/new").Body)
	require.NoError(t, err)
	require.Equal(t, "# "+title+"\n\nTỉ lệ **1:15**, xem [hướng dẫn](https://doigio.vn/v60).", form.Get("text"))
	require.Equal(t, "public", w.places.last("/brewpage/api/html").Query.Get("ns"))

	// Anonymous pages come with the code to change them, and BrewPage with its end.
	list, err := w.svc.Publications(ctx, "brewpage")
	require.NoError(t, err)
	require.Equal(t, []string{"own-1", "2027-01-22", "Pha V60 tại nhà"}, []string{list[0].Note, list[0].Expires, list[0].PostTitle})
	list, err = w.svc.Publications(ctx, "rentry")
	require.NoError(t, err)
	require.Equal(t, "e-1", list[0].Note)

	// Every key is in the keychain and nowhere else: one for each place with an account.
	require.Equal(t, len(specs)-3, w.vault.Len())
}

func indexOf(list []Target, id string) int {
	for i, t := range list {
		if t.ID == id {
			return i
		}
	}
	return 0
}

func TestNothingLeavesWithoutTheReviewOfExactlyIt(t *testing.T) {
	w := newWorld(t)
	ctx := t.Context()
	w.text("devto")
	_, err := w.svc.Connect(ctx, "devto", credentials["devto"])
	require.NoError(t, err)
	posts := w.places.count(http.MethodPost)

	_, err = w.svc.Send(ctx, "", "devto", "p1", "")
	require.Equal(t, "confirm.missing", fault.CodeOf(err))
	_, err = w.svc.Send(ctx, "made-up", "devto", "p1", "")
	require.Equal(t, "confirm.missing", fault.CodeOf(err))

	// An edit after the review stops the post.
	review, err := w.svc.Review(ctx, "devto", "p1", "")
	require.NoError(t, err)
	w.texts.set("devto", seoaio.Draft{Format: "markdown", Title: title, Body: "Một câu khác."})
	_, err = w.svc.Send(ctx, review.Token, "devto", "p1", "")
	require.Equal(t, "confirm.changed", fault.CodeOf(err))
	require.Equal(t, posts, w.places.count(http.MethodPost), "nothing went out")
	list, err := w.svc.Publications(ctx, "devto")
	require.NoError(t, err)
	require.Empty(t, list)

	// A refusal leaves nothing behind; an unclear answer is kept, so the person looks first.
	w.places.failNext("/devto/api/articles", http.StatusUnprocessableEntity)
	review, err = w.svc.Review(ctx, "devto", "p1", "")
	require.NoError(t, err)
	_, err = w.svc.Send(ctx, review.Token, "devto", "p1", "")
	require.Equal(t, "publish.refused", fault.CodeOf(err))
	require.Equal(t, []any{"422", "Title has already been used"}, fault.Format(err).Args)
	list, err = w.svc.Publications(ctx, "devto")
	require.NoError(t, err)
	require.Empty(t, list)

	w.places.failNext("/devto/api/articles", http.StatusBadGateway)
	review, err = w.svc.Review(ctx, "devto", "p1", "")
	require.NoError(t, err)
	_, err = w.svc.Send(ctx, review.Token, "devto", "p1", "")
	require.Equal(t, "publish.unsure", fault.CodeOf(err))
	list, err = w.svc.Publications(ctx, "devto")
	require.NoError(t, err)
	require.Equal(t, Unsure, list[0].State)
	require.NotContains(t, w.marks.list, "s1/devto", "an unclear post is not counted")

	// A refusal after a post that worked puts that post back; a mark of the person stays.
	review, err = w.svc.Review(ctx, "devto", "p1", "")
	require.NoError(t, err)
	sent, err := w.svc.Send(ctx, review.Token, "devto", "p1", "")
	require.NoError(t, err)
	w.marks.list["s1/devto"] = directory.Mark{State: directory.Approved, Day: "2026-12-20", Note: "đã duyệt"}
	w.places.failNext("/devto/api/articles", http.StatusUnprocessableEntity)
	review, err = w.svc.Review(ctx, "devto", "p1", "")
	require.NoError(t, err)
	_, err = w.svc.Send(ctx, review.Token, "devto", "p1", "")
	require.Error(t, err)
	list, err = w.svc.Publications(ctx, "devto")
	require.NoError(t, err)
	require.Equal(t, sent.URL, list[0].URL)
	review, err = w.svc.Review(ctx, "devto", "p1", "")
	require.NoError(t, err)
	_, err = w.svc.Send(ctx, review.Token, "devto", "p1", "")
	require.NoError(t, err)
	require.Equal(t, directory.Approved, w.marks.list["s1/devto"].State)

	// A key goes only to the place it belongs to.
	a, err := w.svc.access(ctx, specs[2], "https://elsewhere.example")
	require.Equal(t, "publish.no_account", fault.CodeOf(err))
	require.Empty(t, a.Key.Reveal())
	acc, err := w.svc.account(ctx, "kind = ?", "devto")
	require.NoError(t, err)
	key, err := w.vault.Get(vaultKey(acc.ID))
	require.NoError(t, err)
	_, err = Client{}.Send(ctx, confirm.Ticket{}, Access{Spec: specs[2], Base: "https://dev.to", Account: acc, Key: key}, Submission{Kind: "devto", Endpoint: "https://evil.example", AccountID: acc.ID})
	require.Equal(t, "confirm.changed", fault.CodeOf(err))
}

func TestThePlaceSaysWhatItTakes(t *testing.T) {
	w := newWorld(t)
	ctx := t.Context()
	for _, k := range []string{"bluesky", "qiita", "lemmy", "devto", "discourse"} {
		w.text(k)
	}
	_, err := w.svc.Review(ctx, "plain-site", "p1", "")
	require.Equal(t, "publish.not_api", fault.CodeOf(err))
	_, err = w.svc.Review(ctx, "mastodon", "p1", "")
	require.Equal(t, "draft.not_found", fault.CodeOf(err))
	_, err = w.svc.Review(ctx, "devto", "p1", "")
	require.Equal(t, "publish.no_account", fault.CodeOf(err))

	w.texts.set("discourse", seoaio.Draft{Format: "markdown", Title: "Ngắn", Body: "Nội dung đủ dài cho diễn đàn."})
	_, err = w.svc.Review(ctx, "discourse", "p1", "7")
	require.Equal(t, "publish.title_short", fault.CodeOf(err))
	w.texts.set("discourse", seoaio.Draft{Format: "markdown", Body: "Nội dung."})
	_, err = w.svc.Review(ctx, "discourse", "p1", "7")
	require.Equal(t, "publish.needs_title", fault.CodeOf(err))

	w.texts.set("bluesky", seoaio.Draft{Format: "plain", Body: strings.Repeat("ạ", 301)})
	_, err = w.svc.Review(ctx, "bluesky", "p1", "")
	require.Equal(t, "publish.too_long", fault.CodeOf(err))
	require.Equal(t, []any{301, 300}, fault.Format(err).Args)
	// A text written for another format is made fit: Bluesky gets the words of HTML.
	w.texts.set("bluesky", seoaio.Draft{Format: "html", Body: "<p>Xem <a href=\"https://doigio.vn\">trang</a></p>"})
	_, err = w.svc.Connect(ctx, "bluesky", credentials["bluesky"])
	require.NoError(t, err)
	r, err := w.svc.Review(ctx, "bluesky", "p1", "")
	require.NoError(t, err)
	require.Equal(t, "Xem trang (https://doigio.vn)", r.Submission.Body)
	require.Empty(t, r.Submission.Title, "Bluesky shows no title")

	_, err = w.svc.Connect(ctx, "qiita", credentials["qiita"])
	require.NoError(t, err)
	w.svc.Posts = writings{"p1": {ID: "p1", SiteID: "s1", Title: "Pha V60"}}
	_, err = w.svc.Review(ctx, "qiita", "p1", "")
	require.Equal(t, "publish.needs_tags", fault.CodeOf(err))

	_, err = w.svc.Connect(ctx, "lemmy", credentials["lemmy"])
	require.NoError(t, err)
	_, err = w.svc.Review(ctx, "lemmy", "p1", "")
	require.Equal(t, "publish.needs_target", fault.CodeOf(err))
	_, err = w.svc.Review(ctx, "lemmy", "p1", "404")
	require.Equal(t, "publish.unknown_target", fault.CodeOf(err))

	w.texts.set("lemmy", seoaio.Draft{Format: "markdown", Title: strings.Repeat("a", 201), Body: "b"})
	_, err = w.svc.Review(ctx, "lemmy", "p1", "9")
	require.Equal(t, "publish.title_long", fault.CodeOf(err))

	w.texts.mu.Lock()
	d := w.texts.drafts["devto/p1"]
	d.State = seoaio.Writing
	w.texts.drafts["devto/p1"] = d
	w.texts.mu.Unlock()
	_, err = w.svc.Connect(ctx, "devto", credentials["devto"])
	require.NoError(t, err)
	_, err = w.svc.Review(ctx, "devto", "p1", "")
	require.Equal(t, "publish.no_text", fault.CodeOf(err))
}

func TestAccountsKeepTheirKeyInTheKeychain(t *testing.T) {
	w := newWorld(t)
	ctx := t.Context()

	_, err := w.svc.Connect(ctx, "devto", Credentials{})
	require.Equal(t, "publish.needs_key", fault.CodeOf(err))
	_, err = w.svc.Connect(ctx, "lemmy", Credentials{Username: "lan"})
	require.Equal(t, "publish.needs_password", fault.CodeOf(err))
	_, err = w.svc.Connect(ctx, "tumblr", Credentials{Username: "tok", Secret: "s"})
	require.Equal(t, "publish.needs_app", fault.CodeOf(err))
	_, err = w.svc.Connect(ctx, "telegraph", Credentials{})
	require.Equal(t, "publish.needs_name", fault.CodeOf(err))
	_, err = w.svc.Connect(ctx, "devto", Credentials{Secret: "wrong"})
	require.Equal(t, "publish.sign_in", fault.CodeOf(err))
	require.Equal(t, 0, w.vault.Len())

	first, err := w.svc.Connect(ctx, "devto", credentials["devto"])
	require.NoError(t, err)
	second, err := w.svc.Connect(ctx, "devto", credentials["devto"])
	require.NoError(t, err)
	require.NotEqual(t, first.ID, second.ID)
	list, err := w.svc.Accounts(ctx)
	require.NoError(t, err)
	require.Len(t, list, 1, "one account for each kind and server")
	require.Equal(t, 1, w.vault.Len())

	// The password of WriteFreely and Lemmy is swapped for their key; only the key stays.
	acc, err := w.svc.Connect(ctx, "lemmy", credentials["lemmy"])
	require.NoError(t, err)
	key, err := w.vault.Get(vaultKey(acc.ID))
	require.NoError(t, err)
	require.Equal(t, "lemmy-jwt", key.Reveal())
	require.Equal(t, []Target{{ID: "9", Name: "Cà phê", Slug: "coffee"}}, acc.Targets)

	require.NoError(t, w.svc.Disconnect(ctx, acc.ID))
	require.NoError(t, w.svc.Disconnect(ctx, second.ID))
	require.Equal(t, 0, w.vault.Len())
	require.Equal(t, "publish.no_account", fault.CodeOf(w.svc.Disconnect(ctx, acc.ID)))
}

func TestForumKeyComesThroughTheBrowser(t *testing.T) {
	w := newWorld(t)
	ctx := t.Context()

	_, err := w.svc.Connect(ctx, "discourse", Credentials{Secret: "abc"})
	require.Equal(t, "publish.ask_again", fault.CodeOf(err), "no request yet")
	require.Equal(t, "publish.bad_paste", fault.CodeOf(w.discourse(t, func(string) string { return "another" })))
	require.Equal(t, "publish.bad_paste", fault.CodeOf(w.connectPaste(t, "không phải base64")))

	require.NoError(t, w.discourse(t, func(n string) string { return n }))
	acc, err := w.svc.account(ctx, "kind = ?", "discourse")
	require.NoError(t, err)
	require.Equal(t, "lan", acc.Name)
	require.Equal(t, []Target{{ID: "5", Name: "Showcase", Slug: "showcase"}, {ID: "7", Name: "Showcase › Tools", Slug: "tools"}}, acc.Targets)
	// The answer is used once.
	require.Equal(t, "publish.ask_again", fault.CodeOf(w.connectPaste(t, "abc")))

	// A new key keeps the name of the app, so the forum replaces the old key.
	require.NoError(t, w.discourse(t, func(n string) string { return n }))
	again, err := w.svc.account(ctx, "kind = ?", "discourse")
	require.NoError(t, err)
	require.Equal(t, acc.Client, again.Client)

	// A request in the browser lasts half an hour.
	_, err = w.svc.Ask(ctx, "discourse")
	require.NoError(t, err)
	w.now = w.now.Add(31 * time.Minute)
	require.Equal(t, "publish.ask_again", fault.CodeOf(w.connectPaste(t, "abc")))

	_, err = w.svc.Ask(ctx, "devto")
	require.Equal(t, "publish.no_browser", fault.CodeOf(err))
}

func (w *world) connectPaste(t *testing.T, text string) error {
	t.Helper()
	_, err := w.svc.Connect(t.Context(), "discourse", Credentials{Secret: text})
	return err
}

// The example of Twitter's documentation of OAuth 1.0a.
func TestOAuthSignatureFollowsTheStandard(t *testing.T) {
	k := tumblrKeys{
		ConsumerKey: "xvz1evFS4wEEPTGEFPHBog", ConsumerSecret: "kAcSOqF21Fu85e7zjz7ZN2U4ZRhfV3WpwPAoE3Z7kBw",
		Token: "370773112-GmHxMAgYyLbNEtIKZeRNFsMKPR9EyMZeS9weJAEb", TokenSecret: "LswwdoUaIvS8ltyTt5jkRh4J50vUPVVHtR2YPi5kE",
	}
	form := url.Values{"status": {"Hello Ladies + Gentlemen, a signed OAuth request!"}}
	header := oauth1(k, "POST", "https://api.twitter.com/1.1/statuses/update.json?include_entities=true", form, "kYjzVBB8Y0ZFabxSWbWovY3uYSQ2pTgmZeNu2VS4cg", time.Unix(1318622958, 0))
	require.Contains(t, header, `oauth_signature="hCtSmYh%2BiHYCEqBWrE7C7hYmtUk%3D"`)
	require.True(t, strings.HasPrefix(header, `OAuth oauth_consumer_key="xvz1evFS4wEEPTGEFPHBog", oauth_nonce=`))
}

func TestBlueskyFindsLinksInBytes(t *testing.T) {
	text := "Đọc thêm: https://doigio.vn/v60. Và https://a.example/x?y=1)"
	got := facets(text)
	require.Len(t, got, 2)
	first := got[0]["index"].(map[string]int)
	require.Equal(t, "https://doigio.vn/v60", text[first["byteStart"]:first["byteEnd"]])
	require.Equal(t, len("Đọc thêm: "), first["byteStart"], "bytes, not letters")
	second := got[1]["index"].(map[string]int)
	require.Equal(t, "https://a.example/x?y=1", text[second["byteStart"]:second["byteEnd"]])
}

func TestTelegraphGetsOnlyWhatItShows(t *testing.T) {
	got, err := json.Marshal(nodes(`<h2>Tiêu đề</h2><table><tr><td>ô</td></tr></table><p><a href="javascript:alert(1)" onclick="x">link</a><img src="https://a.example/i.png" alt="ảnh"></p><iframe src="https://x"></iframe>`))
	require.NoError(t, err)
	require.JSONEq(t, `[{"tag":"h3","children":["Tiêu đề"]},"ô",{"tag":"p","children":[{"tag":"a","children":["link"]},{"tag":"img","attrs":{"src":"https://a.example/i.png"}}]}]`, string(got))
}

func TestTheServerOfAPlace(t *testing.T) {
	devto, _ := find("devto")
	discourse, _ := find("discourse")
	require.Equal(t, "https://dev.to", Base(devto, directory.Directory{URL: "https://forem.example"}))
	require.Equal(t, "https://forum.example:8443", Base(discourse, directory.Directory{URL: "https://Forum.Example:8443/c/tools?x=1"}))
	require.Empty(t, Base(discourse, directory.Directory{URL: "http://forum.example"}), "only https")
	require.Empty(t, Base(discourse, directory.Directory{URL: "trang chủ"}))

	s := &Service{}
	kinds := s.Kinds()
	kinds[0].Kind = "changed"
	require.Equal(t, "discourse", s.Kinds()[0].Kind, "the list belongs to the package")
}

func TestALoginBeforeThePostIsNotAnUnclearPost(t *testing.T) {
	w := newWorld(t)
	ctx := t.Context()
	w.text("bluesky")
	_, err := w.svc.Connect(ctx, "bluesky", credentials["bluesky"])
	require.NoError(t, err)
	review, err := w.svc.Review(ctx, "bluesky", "p1", "")
	require.NoError(t, err)

	w.places.failNext("/bluesky/xrpc/com.atproto.server.createSession", http.StatusBadGateway)
	_, err = w.svc.Send(ctx, review.Token, "bluesky", "p1", "")
	require.Equal(t, "publish.not_sent", fault.CodeOf(err))
	require.Empty(t, w.places.last("/bluesky/xrpc/com.atproto.repo.createRecord").Path)
	list, err := w.svc.Publications(ctx, "bluesky")
	require.NoError(t, err)
	require.Empty(t, list)
}

func TestKeysGoOnlyToPublicServers(t *testing.T) {
	w := newWorld(t)
	ctx := t.Context()
	for address, code := range map[string]string{
		"https://10.0.0.1":        "address.private",
		"https://127.0.0.1:1":     "address.private",
		"https://169.254.169.254": "address.private",
	} {
		w.svc.Base = func(Spec, directory.Directory) string { return address }
		_, err := w.svc.Connect(ctx, "devto", credentials["devto"])
		require.Equal(t, code, fault.CodeOf(err), address)
	}
	require.Equal(t, 0, w.vault.Len())
}

func TestThePlaceSaysWhoWouldPost(t *testing.T) {
	w := newWorld(t)
	ctx := t.Context()

	p, err := w.svc.Place(ctx, "discourse")
	require.NoError(t, err)
	require.Nil(t, p.Account)
	require.Equal(t, ByBrowser, p.Spec.Sign)
	require.NoError(t, w.discourse(t, func(n string) string { return n }))
	p, err = w.svc.Place(ctx, "discourse")
	require.NoError(t, err)
	require.Equal(t, "lan", p.Account.Name)
	require.Equal(t, "7", p.Target, "the address of the place names the category tools")

	p, err = w.svc.Place(ctx, "mastodon")
	require.NoError(t, err)
	require.Equal(t, "https://"+p.Host+"/settings/applications", p.Help)
	p, err = w.svc.Place(ctx, "rentry")
	require.NoError(t, err)
	require.True(t, p.Spec.Anonymous)
	require.Nil(t, p.Account)
	_, err = w.svc.Place(ctx, "plain-site")
	require.Equal(t, "publish.not_api", fault.CodeOf(err))
}
