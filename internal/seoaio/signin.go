package seoaio

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"time"
)

// newPKCE returns a verifier, which stays in this app, and its S256 challenge, which goes
// through the browser.
func newPKCE() (verifier, challenge string) {
	verifier = randomText()
	sum := sha256.Sum256([]byte(verifier))
	return verifier, base64.RawURLEncoding.EncodeToString(sum[:])
}

func randomText() string {
	raw := make([]byte, 32)
	_, _ = rand.Read(raw) // never fails on supported systems
	return base64.RawURLEncoding.EncodeToString(raw)
}

// answer is what the browser brings back.
type answer struct {
	code    string
	refused bool
}

// callback listens on 127.0.0.1, on a port the system picks, for as long as one sign-in
// takes. Only the browser on this computer can reach it.
type callback struct {
	redirect string
	answers  chan answer
	server   *http.Server
}

func listen(ctx context.Context, state string) (*callback, error) {
	l, err := (&net.ListenConfig{}).Listen(ctx, "tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("listen for the browser: %w", err)
	}
	host := "127.0.0.1:" + strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
	c := &callback{redirect: "http://" + host + "/callback", answers: make(chan answer, 1)}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /callback", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		// Another page could guess the port, but not the state.
		if r.Host != host || subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(state)) != 1 {
			http.Error(w, "", http.StatusBadRequest)
			return
		}
		got := answer{code: q.Get("code"), refused: q.Get("error") != "" || q.Get("code") == ""}
		done(w, got.refused)
		select {
		case c.answers <- got:
		default: // only the first answer counts
		}
	})
	c.server = &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = c.server.Serve(l) }()
	return c, nil
}

// close stops listening once the browser has its page.
// close stops listening, also when the sign-in ended because ctx was cancelled.
func (c *callback) close(ctx context.Context) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	_ = c.server.Shutdown(ctx)
}

// done is the page the browser shows at the end, in both languages of the app.
func done(w http.ResponseWriter, refused bool) {
	text := "Đã đăng nhập SEOAIO Desktop. Bạn có thể đóng trang này và quay lại ứng dụng.</p><p lang=\"en\">Signed in to SEOAIO Desktop. You can close this page and go back to the app."
	if refused {
		text = "SEOAIO Desktop chưa được đăng nhập. Bạn có thể đóng trang này.</p><p lang=\"en\">SEOAIO Desktop was not signed in. You can close this page."
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cache-Control", "no-store")
	_, _ = fmt.Fprintf(w, `<!doctype html><html lang="vi"><meta charset="utf-8"><title>SEOAIO Desktop</title>
<body style="font-family:system-ui,sans-serif;max-width:32rem;margin:15vh auto;padding:0 1.5rem;line-height:1.5"><h1 style="font-size:1.25rem">SEOAIO Desktop</h1><p>%s</p></body></html>`, text)
}
