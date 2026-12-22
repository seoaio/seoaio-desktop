// Package wptest is a small WordPress for tests. It remembers every request.
package wptest

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// Account of the test website.
const (
	Username = "editor"
	Password = "abcd EFGH 1234 ijkl"
)

// Request that reached the website.
type Request struct {
	Method string
	Route  string
	Body   map[string]any
}

// Site is a running WordPress.
type Site struct {
	*httptest.Server

	mu       sync.Mutex
	requests []Request
	tags     map[string]int
	// Answer, if set, may answer a request itself by returning true.
	Answer func(w http.ResponseWriter, r Request) bool
	// ReadOnly takes the right to publish from the account.
	ReadOnly bool
}

// New starts a website that knows the tag "SEO".
func New(t testing.TB) *Site {
	t.Helper()
	s := &Site{tags: map[string]int{"SEO": 7}}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.Close)
	return s
}

// Requests returns what arrived so far.
func (s *Site) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Request(nil), s.requests...)
}

// Writes returns the requests that change something.
func (s *Site) Writes() []Request {
	out := []Request{}
	for _, r := range s.Requests() {
		if r.Method != http.MethodGet {
			out = append(out, r)
		}
	}
	return out
}

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// Refuse answers like WordPress does.
func Refuse(w http.ResponseWriter, status int, code, message string) {
	reply(w, status, map[string]any{"code": code, "message": message, "data": map[string]any{"status": status}})
}

func (s *Site) serve(w http.ResponseWriter, r *http.Request) {
	req := Request{Method: r.Method, Route: r.URL.Query().Get("rest_route")}
	if raw, _ := io.ReadAll(r.Body); len(raw) > 0 {
		_ = json.Unmarshal(raw, &req.Body)
	}
	s.mu.Lock()
	s.requests = append(s.requests, req)
	s.mu.Unlock()
	if s.Answer != nil && s.Answer(w, req) {
		return
	}
	if user, pass, _ := r.BasicAuth(); user != Username || pass != Password {
		Refuse(w, http.StatusUnauthorized, "incorrect_password", "The provided password is an invalid application password.")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	switch req.Method + " " + req.Route {
	case "GET /wp/v2/users/me":
		reply(w, http.StatusOK, map[string]any{"name": "Biên tập", "capabilities": map[string]bool{"publish_posts": !s.ReadOnly}})
	case "GET /wp/v2/tags":
		found := []map[string]any{}
		for name, id := range s.tags {
			if strings.Contains(strings.ToLower(name), strings.ToLower(r.URL.Query().Get("search"))) {
				found = append(found, map[string]any{"id": id, "name": strings.ReplaceAll(name, "&", "&amp;")})
			}
		}
		reply(w, http.StatusOK, found)
	case "POST /wp/v2/tags":
		name, _ := req.Body["name"].(string)
		s.tags[name] = 100 + len(s.tags)
		reply(w, http.StatusCreated, map[string]any{"id": s.tags[name], "name": name})
	case "POST /wp/v2/posts":
		reply(w, http.StatusCreated, map[string]any{"id": 42, "link": s.URL + "/?p=42", "status": req.Body["status"]})
	default:
		Refuse(w, http.StatusNotFound, "rest_no_route", "No route was found.")
	}
}
