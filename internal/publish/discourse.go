package publish

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1" //nolint:gosec // G505: Discourse locks its key with RSA-OAEP over SHA-1; that is no hash of a secret.
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/secret"
)

// A Discourse forum gives a key through the browser. The app makes a key pair; the person
// agrees on the forum, which shows the key locked with the public half; the person pastes it
// here and only this app can open it. The forum then knows the app as SEOAIO Desktop, and the
// person can withdraw it there at any time.

const appName = "SEOAIO Desktop"

// Ask returns the address where the person lets this app post on a forum. It reaches nothing:
// the browser does.
func (s *Service) Ask(ctx context.Context, directoryID string) (string, error) {
	_, spec, base, err := s.where(ctx, directoryID)
	if err != nil {
		return "", err
	}
	if spec.Sign != ByBrowser {
		return "", fault.New("publish.no_browser")
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return "", fault.New("publish.ask_again").WithCause(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return "", fault.New("publish.ask_again").WithCause(err)
	}
	h := host(base)
	// The same app on the same forum gets the same name: a new key then replaces the old one.
	client := storeID()
	if earlier, err := s.account(ctx, "kind = ? AND host = ?", spec.Kind, h); err == nil && earlier.Client != "" {
		client = earlier.Client
	}
	a := ask{key: key, nonce: rand.Text(), client: client, expires: s.Now().Add(askLife)}
	s.mu.Lock()
	if s.asks == nil {
		s.asks = map[string]ask{}
	}
	s.asks[h] = a
	s.mu.Unlock()
	q := url.Values{
		"application_name": {appName}, "client_id": {a.client}, "scopes": {"write"}, "nonce": {a.nonce}, "padding": {"oaep"},
		"public_key": {string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))},
	}
	return base + "/user-api-key/new?" + q.Encode(), nil
}

// answer opens the text that the forum showed. It must answer the latest request for that
// forum, within its time.
func (s *Service) answer(h, text string) (secret.Text, string, error) {
	s.mu.Lock()
	a, ok := s.asks[h]
	s.mu.Unlock()
	if !ok || s.Now().After(a.expires) {
		return secret.Text{}, "", fault.New("publish.ask_again")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(text), ""))
	if err != nil {
		return secret.Text{}, "", fault.New("publish.bad_paste").WithCause(err)
	}
	plain, err := rsa.DecryptOAEP(sha1.New(), nil, a.key, raw, nil) //nolint:gosec // G401: Discourse locks the key with OAEP over SHA-1.
	if err != nil {
		return secret.Text{}, "", fault.New("publish.bad_paste").WithCause(err)
	}
	var payload struct {
		Key   string `json:"key"`
		Nonce string `json:"nonce"`
	}
	if err := json.Unmarshal(plain, &payload); err != nil || payload.Key == "" || payload.Nonce != a.nonce {
		return secret.Text{}, "", fault.New("publish.bad_paste")
	}
	s.mu.Lock()
	delete(s.asks, h)
	s.mu.Unlock()
	return secret.NewText(payload.Key), a.client, nil
}

func discourseHeader(a Access) map[string]string {
	return map[string]string{"User-Api-Key": a.Key.Reveal(), "User-Api-Client-Id": a.Account.Client}
}

func discourseSignIn(ctx context.Context, c *http.Client, a Access, _ SignIn) (Identity, error) {
	var me struct {
		CurrentUser struct {
			Username string `json:"username"`
		} `json:"current_user"`
	}
	if err := get(ctx, c, a.Base+"/session/current.json", discourseHeader(a), &me); err != nil {
		return Identity{}, err
	}
	if me.CurrentUser.Username == "" {
		return Identity{}, fault.New("publish.sign_in")
	}
	list, err := discourseTargets(ctx, c, a)
	return Identity{Name: me.CurrentUser.Username, Targets: list}, err
}

type discourseCategory struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
	// Permission is 1 where the person may start topics, 2 where only reply, 3 where only read.
	Permission    *int                `json:"permission"`
	Subcategories []discourseCategory `json:"subcategory_list"`
}

// discourseTargets lists the categories where the person may start a topic.
func discourseTargets(ctx context.Context, c *http.Client, a Access) ([]Target, error) {
	var list struct {
		CategoryList struct {
			Categories []discourseCategory `json:"categories"`
		} `json:"category_list"`
	}
	if err := get(ctx, c, a.Base+"/categories.json?include_subcategories=true", discourseHeader(a), &list); err != nil {
		return nil, err
	}
	out := []Target{}
	var walk func(cs []discourseCategory, parent string)
	walk = func(cs []discourseCategory, parent string) {
		for _, cat := range cs {
			name := cat.Name
			if parent != "" {
				name = parent + " › " + name
			}
			if cat.Permission == nil || *cat.Permission == 1 {
				out = append(out, Target{ID: strconv.Itoa(cat.ID), Name: name, Slug: cat.Slug})
			}
			walk(cat.Subcategories, name)
		}
	}
	walk(list.CategoryList.Categories, "")
	return out, nil
}

func discourseSend(ctx context.Context, c *http.Client, a Access, s Submission) (Result, error) {
	in := map[string]any{"title": s.Title, "raw": s.Body}
	if s.Target.ID != "" {
		id, err := strconv.Atoi(s.Target.ID)
		if err != nil {
			return Result{}, fault.New("publish.unknown_target")
		}
		in["category"] = id
	}
	var out struct {
		TopicID   int    `json:"topic_id"`
		TopicSlug string `json:"topic_slug"`
		Action    string `json:"action"`
	}
	if err := postJSON(ctx, c, a.Base+"/posts.json", discourseHeader(a), in, &out); err != nil {
		return Result{}, err
	}
	switch {
	case out.Action == "enqueued":
		return Result{Waiting: true}, nil // a moderator lets it through first
	case out.TopicID == 0:
		return Result{}, nil
	}
	return Result{URL: a.Base + "/t/" + url.PathEscape(or(out.TopicSlug, "topic")) + "/" + strconv.Itoa(out.TopicID)}, nil
}
