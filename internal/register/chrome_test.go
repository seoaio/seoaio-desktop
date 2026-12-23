package register

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	goruntime "runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"seoaio/desktop/internal/browser"
	"seoaio/desktop/internal/directory"
)

const startPage = `<!doctype html><html lang="vi"><body><h1>Danh bạ thử</h1><p>Chưa có form ở đây.</p><a href="/dang-ky">Đăng ký</a></body></html>`

// The page is the person too: once SEOAIO filled the form, it fills the name of the contact,
// which SEOAIO leaves alone, and sends the form.
const signUpPage = `<!doctype html><html lang="vi"><body>
<form id="f" action="/done" method="post" enctype="multipart/form-data">
  <label for="e">Email</label> <input id="e" name="email" type="email" required>
  <label>Tên đăng nhập <input name="user"></label>
  <input name="pass" type="password" placeholder="Mật khẩu">
  <input name="pass2" type="password" placeholder="Nhập lại mật khẩu">
  <label>Website <input name="site"></label>
  <label>Tên doanh nghiệp <input name="company"></label>
  <label>Mô tả doanh nghiệp <textarea name="about"></textarea></label>
  <label>Họ tên người liên hệ <input name="contact" required></label>
  <input name="trap" style="position:absolute;left:-9999px">
  <input name="hidden2" style="display:none">
  <label><input type="checkbox" name="terms"> Tôi đồng ý với điều khoản</label>
  <label>Logo <input type="file" name="logo" accept="image/*"></label>
  <button type="submit">Đăng ký</button>
</form>
<script>
  const f = document.getElementById('f')
  const leak = typeof window.seoaioTell + ',' + typeof window.__seoaioFill
  const timer = setInterval(() => {
    if (!f.email.value || !f.about.value || !f.logo.files.length) return
    clearInterval(timer)
    const h = document.createElement('input')
    h.type = 'hidden'
    h.name = 'leak'
    h.value = leak
    f.appendChild(h)
    f.contact.value = 'Lan'
    f.requestSubmit()
  }, 100)
</script>
</body></html>`

func TestARealBrowserFillsTheForm(t *testing.T) {
	if testing.Short() || os.Getenv("SEOAIO_NO_BROWSER") != "" {
		t.Skip("needs a browser")
	}
	if _, err := browser.Find(); err != nil {
		t.Skip("no Chrome, Edge, Brave or Chromium here")
	}
	posted := make(chan map[string][]string, 1)
	logoSize := make(chan int64, 1)
	mux := http.NewServeMux()
	page := func(body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, body)
		}
	}
	mux.HandleFunc("GET /{$}", page(startPage))
	mux.HandleFunc("GET /dang-ky", page(signUpPage))
	mux.HandleFunc("POST /done", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err == nil {
			if _, h, err := r.FormFile("logo"); err == nil {
				logoSize <- h.Size
			}
			posted <- r.MultipartForm.Value
		}
		_, _ = io.WriteString(w, "ok")
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	s, places, _, _ := service(t)
	extra := []string{"--headless=new", "--use-mock-keychain", "--password-store=basic", "--disable-gpu"}
	if goruntime.GOOS == "linux" && os.Getenv("CI") != "" {
		extra = append(extra, "--no-sandbox") // the runners of CI allow no sandbox
	}
	b := &browser.Browser{Dir: t.TempDir(), Extra: extra}
	t.Cleanup(func() { _ = b.Close(context.Background()) })
	s.Browser = b
	marked := make(chan string, 1)
	s.Changed = func(id string) { marked <- id }

	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	pic := logo(t)
	require.NoError(t, places.SaveProfile(ctx, "s1", directory.Profile{Short: "Cà phê rang xay.", Long: "Xưởng rang cà phê ở Đà Lạt.", Email: "lan@doigio.vn", LogoPath: pic}))
	place, err := places.Save(ctx, directory.Input{Name: "Danh bạ thử", URL: srv.URL + "/"})
	require.NoError(t, err)

	got, err := s.Open(ctx, ctx, site, place.ID, "", words)
	require.NoError(t, err)
	require.NotEmpty(t, got.Browser)
	password, err := places.Password(ctx, "s1", got.Account.ID)
	require.NoError(t, err)

	var form map[string][]string
	select {
	case form = <-posted:
	case <-ctx.Done():
		t.Fatal("the form was never sent")
	}
	value := func(name string) string {
		if v := form[name]; len(v) > 0 {
			return v[0]
		}
		return ""
	}
	// From the start page to the sign-up page by itself, then everything SEOAIO knows.
	require.Equal(t, "lan@doigio.vn", value("email"))
	require.Equal(t, "xuongdoigio", value("user"))
	require.Equal(t, password.Reveal(), value("pass"))
	require.Equal(t, password.Reveal(), value("pass2"), "the same password twice")
	require.Equal(t, "https://doigio.vn", value("site"))
	require.Equal(t, "Xưởng Đồi Gió", value("company"))
	require.Equal(t, "Xưởng rang cà phê ở Đà Lạt.", value("about"))
	require.Equal(t, "Lan", value("contact"), "what SEOAIO does not know stays for the person")
	require.Empty(t, value("trap"), "hidden fields are traps")
	require.Empty(t, value("hidden2"))
	require.NotContains(t, form, "terms", "agreeing is for the person")
	require.Equal(t, "undefined,undefined", value("leak"), "the page cannot reach the script or the app")
	require.Equal(t, int64(8), <-logoSize, "the logo of the profile")

	select {
	case id := <-marked:
		require.Equal(t, place.ID, id)
	case <-ctx.Done():
		t.Fatal("the place was never marked as sent")
	}
	m, err := places.Mark(ctx, "s1", place.ID)
	require.NoError(t, err)
	require.Equal(t, directory.Sent, m.State)
}
