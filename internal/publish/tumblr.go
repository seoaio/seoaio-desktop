package publish

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // G505: OAuth 1.0a, which Tumblr speaks, signs with HMAC-SHA1.
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/secret"
)

// Tumblr gives keys to apps, not people, and wants a secret that an open app cannot keep. So
// the person registers an app of their own at Tumblr and copies its two keys and the token
// that Tumblr's API console shows for it. Requests are signed with OAuth 1.0a.

type tumblrKeys struct {
	ConsumerKey    string `json:"consumerKey"`
	ConsumerSecret string `json:"consumerSecret"`
	Token          string `json:"token"`
	TokenSecret    string `json:"tokenSecret"`
}

func tumblrKeysOf(key secret.Text) (tumblrKeys, error) {
	var k tumblrKeys
	if err := json.Unmarshal([]byte(key.Reveal()), &k); err != nil {
		return tumblrKeys{}, fault.New("publish.sign_in").WithCause(err)
	}
	return k, nil
}

// encode is the percent-encoding of OAuth 1.0a (RFC 3986).
func encode(s string) string {
	return strings.NewReplacer("+", "%20", "*", "%2A", "%7E", "~").Replace(url.QueryEscape(s))
}

// oauth1 signs a request: the method, the address and every parameter, the form included.
func oauth1(k tumblrKeys, method, address string, form url.Values, nonce string, at time.Time) string {
	u, _ := url.Parse(address)
	params := url.Values{}
	for key, vs := range u.Query() {
		params[key] = append(params[key], vs...)
	}
	for key, vs := range form {
		params[key] = append(params[key], vs...)
	}
	oauth := map[string]string{
		"oauth_consumer_key": k.ConsumerKey, "oauth_nonce": nonce, "oauth_signature_method": "HMAC-SHA1",
		"oauth_timestamp": strconv.FormatInt(at.Unix(), 10), "oauth_token": k.Token, "oauth_version": "1.0",
	}
	for key, v := range oauth {
		params.Set(key, v)
	}
	pairs := []string{}
	for key, vs := range params {
		for _, v := range vs {
			pairs = append(pairs, encode(key)+"="+encode(v))
		}
	}
	slices.Sort(pairs)
	base := strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Host) + u.EscapedPath()
	text := strings.ToUpper(method) + "&" + encode(base) + "&" + encode(strings.Join(pairs, "&"))
	mac := hmac.New(sha1.New, []byte(encode(k.ConsumerSecret)+"&"+encode(k.TokenSecret)))
	mac.Write([]byte(text))
	oauth["oauth_signature"] = base64.StdEncoding.EncodeToString(mac.Sum(nil))
	names := make([]string, 0, len(oauth))
	for key := range oauth {
		names = append(names, key)
	}
	slices.Sort(names)
	parts := make([]string, 0, len(names))
	for _, key := range names {
		parts = append(parts, encode(key)+`="`+encode(oauth[key])+`"`)
	}
	return "OAuth " + strings.Join(parts, ", ")
}

func tumblrHeader(k tumblrKeys, method, address string, form url.Values) map[string]string {
	return map[string]string{"Authorization": oauth1(k, method, address, form, rand.Text(), time.Now())}
}

func tumblrInfo(ctx context.Context, c *http.Client, base string, k tumblrKeys) (string, []Target, error) {
	var out struct {
		Response struct {
			User struct {
				Name  string `json:"name"`
				Blogs []struct {
					Name    string `json:"name"`
					Title   string `json:"title"`
					Primary bool   `json:"primary"`
				} `json:"blogs"`
			} `json:"user"`
		} `json:"response"`
	}
	address := base + "/v2/user/info"
	if err := get(ctx, c, address, tumblrHeader(k, http.MethodGet, address, nil), &out); err != nil {
		return "", nil, err
	}
	list := []Target{}
	for _, b := range out.Response.User.Blogs {
		t := Target{ID: b.Name, Name: or(b.Title, b.Name), Slug: b.Name}
		if b.Primary {
			list = append([]Target{t}, list...)
		} else {
			list = append(list, t)
		}
	}
	return out.Response.User.Name, list, nil
}

func tumblrSignIn(ctx context.Context, c *http.Client, a Access, in SignIn) (Identity, error) {
	k := tumblrKeys{ConsumerKey: in.AppKey, ConsumerSecret: in.AppSecret.Reveal(), Token: in.Username, TokenSecret: in.Password.Reveal()}
	name, list, err := tumblrInfo(ctx, c, a.Base, k)
	if err != nil {
		return Identity{}, err
	}
	raw, err := json.Marshal(k)
	if err != nil {
		return Identity{}, err
	}
	return Identity{Name: name, Key: secret.NewText(string(raw)), Targets: list}, nil
}

func tumblrTargets(ctx context.Context, c *http.Client, a Access) ([]Target, error) {
	k, err := tumblrKeysOf(a.Key)
	if err != nil {
		return nil, err
	}
	_, list, err := tumblrInfo(ctx, c, a.Base, k)
	return list, err
}

func tumblrSend(ctx context.Context, c *http.Client, a Access, s Submission) (Result, error) {
	k, err := tumblrKeysOf(a.Key)
	if err != nil {
		return Result{}, err
	}
	form := url.Values{"type": {"text"}, "title": {s.Title}, "body": {s.Body}, "format": {"html"}, "state": {"published"}}
	if len(s.Tags) > 0 {
		form.Set("tags", strings.Join(s.Tags, ","))
	}
	address := a.Base + "/v2/blog/" + url.PathEscape(s.Target.ID) + "/post"
	var out struct {
		Response struct {
			ID       json.Number `json:"id"`
			IDString string      `json:"id_string"`
		} `json:"response"`
	}
	if _, err := postForm(ctx, c, address, tumblrHeader(k, "POST", address, form), form, &out); err != nil {
		return Result{}, err
	}
	id := or(out.Response.IDString, out.Response.ID.String())
	if id == "" {
		return Result{}, nil
	}
	return Result{URL: "https://www.tumblr.com/" + url.PathEscape(s.Target.ID) + "/" + id}, nil
}
