package register

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	goruntime "runtime"
	"strings"
	"sync/atomic"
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

// Every page has a newsletter, a sign-in form in its head and both links, as many places do.
const signInStart = `<!doctype html><html lang="vi"><body>
<form action="/news" method="post"><input type="email" name="news" placeholder="Email"><button>Đăng ký nhận tin</button></form>
<a href="/dang-ky">Đăng ký</a> <a href="/google">Đăng nhập bằng Google</a> <a href="/vao">Đăng nhập</a></body></html>`

const signInPage = `<!doctype html><html lang="vi"><body>
<form action="/news" method="post"><input type="email" name="news" placeholder="Email"><button>Đăng ký nhận tin</button></form>
<form action="/dang-ky" method="post"><input name="new_user" placeholder="Tên đăng nhập"><input name="new_pass" type="password" autocomplete="new-password"><button>Tạo tài khoản</button></form>
<form id="f" action="/in" method="post">
  <label>Tên đăng nhập hoặc email <input name="user" required></label>
  <input name="pass" type="password" placeholder="Mật khẩu">
  <label><input type="checkbox" name="remember"> Ghi nhớ</label>
  <button type="submit">Đăng nhập</button>
</form>
<div style="height:3000px"></div>
<script>
  scrollTo(0, 2000) // the form is above what shows, not hidden
  const f = document.getElementById('f')
  let emptied = false
  const timer = setInterval(() => {
    if (!f.user.value || !f.pass.value) return
    if (!emptied) {
      emptied = true // a page that starts late forgets what was filled in
      f.reset()
      return
    }
    clearInterval(timer)
    for (const name of ['news', 'new_user', 'new_pass']) {
      const h = document.createElement('input')
      h.type = 'hidden'
      h.name = 'other_' + name
      h.value = document.getElementsByName(name)[0].value
      f.appendChild(h)
    }
    f.requestSubmit()
  }, 100)
</script></body></html>`

// After signing in, the form to submit the website is filled in, not the one for a new password.
const insidePage = `<!doctype html><html lang="vi"><body>
<form><input type="password" name="new" id="new" autocomplete="new-password"><button>Đổi mật khẩu</button></form>
<form id="f" action="/done" method="post"><label>Website <input name="site"></label><label>Mô tả <textarea name="about"></textarea></label><button>Gửi</button></form>
<script>
  const f = document.getElementById('f')
  const timer = setInterval(() => {
    if (!f.site.value || !f.about.value) return
    clearInterval(timer)
    const h = document.createElement('input')
    h.type = 'hidden'
    h.name = 'new'
    h.value = document.getElementById('new').value
    f.appendChild(h)
    f.requestSubmit()
  }, 100)
</script></body></html>`

// headless gives the service a real browser without a window, or skips the test.
func headless(t *testing.T, s *Service) {
	t.Helper()
	if testing.Short() || os.Getenv("SEOAIO_NO_BROWSER") != "" {
		t.Skip("needs a browser")
	}
	if _, err := browser.Find(); err != nil {
		t.Skip("no Chrome, Edge, Brave or Chromium here")
	}
	extra := []string{"--headless=new", "--use-mock-keychain", "--password-store=basic", "--disable-gpu"}
	if goruntime.GOOS == "linux" && os.Getenv("CI") != "" {
		extra = append(extra, "--no-sandbox") // the runners of CI allow no sandbox
	}
	b := &browser.Browser{Dir: t.TempDir(), Extra: extra}
	t.Cleanup(func() { _ = b.Close(context.Background()) })
	s.Browser = b
}

func page(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, body)
	}
}

func TestARealBrowserSignsIn(t *testing.T) {
	s, places, _, _ := service(t)
	headless(t, s)
	signedIn := make(chan url.Values, 2)
	submitted := make(chan url.Values, 1)
	var refused atomic.Bool
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", page(signInStart))
	mux.HandleFunc("GET /vao", page(signInPage))
	mux.HandleFunc("POST /in", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		signedIn <- r.PostForm
		if refused.CompareAndSwap(false, true) {
			http.Redirect(w, r, "/vao", http.StatusSeeOther) // the place asks once more
			return
		}
		http.Redirect(w, r, "/gui-website", http.StatusSeeOther)
	})
	mux.HandleFunc("GET /gui-website", page(insidePage))
	mux.HandleFunc("POST /done", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		submitted <- r.PostForm
		_, _ = io.WriteString(w, "ok")
	})
	wrong := make(chan string, 8)
	for _, path := range []string{"/dang-ky", "/google", "/news"} {
		mux.HandleFunc(path, func(http.ResponseWriter, *http.Request) { wrong <- path })
	}
	srv := httptest.NewServer(mux)
	defer srv.Close()

	marked := make(chan string, 2)
	s.Changed = func(id string) { marked <- id }
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	require.NoError(t, places.SaveProfile(ctx, "s1", directory.Profile{Long: "Xưởng rang cà phê ở Đà Lạt.", Email: "lan@doigio.vn"}))
	place, err := places.Save(ctx, directory.Input{Name: "Danh bạ thử", URL: srv.URL + "/"})
	require.NoError(t, err)
	_, err = places.SaveAccount(ctx, "s1", directory.AccountInput{DirectoryID: place.ID, Login: "Lan.DoiGio", Email: "lan@doigio.vn", Password: "Mat-khau-cu-1"})
	require.NoError(t, err)

	got, err := s.Open(ctx, ctx, site, place.ID, "", How{SignIn: true}, words)
	require.NoError(t, err)
	require.False(t, got.Created)
	select {
	case form := <-signedIn:
		require.Equal(t, "Lan.DoiGio", form.Get("user"), "the name as the person saved it")
		require.Equal(t, "Mat-khau-cu-1", form.Get("pass"))
		require.NotContains(t, form, "remember", "ticking is for the person")
		require.Empty(t, form.Get("other_news"))
		require.Empty(t, form.Get("other_new_user"))
		require.Empty(t, form.Get("other_new_pass"))
	case path := <-wrong:
		t.Fatalf("went to %s instead of the sign-in page", path)
	case <-ctx.Done():
		t.Fatal("the sign-in form was never filled in")
	}
	m, err := places.Mark(ctx, "s1", place.ID)
	require.NoError(t, err)
	require.NotEqual(t, directory.Sent, m.State, "signing in is no submission")
	select {
	case form := <-submitted:
		require.Equal(t, "https://doigio.vn", form.Get("site"))
		require.Equal(t, "Xưởng rang cà phê ở Đà Lạt.", form.Get("about"))
		require.Empty(t, form.Get("new"), "never a new password")
	case <-ctx.Done():
		t.Fatal("the form after signing in was never filled in")
	}
	select {
	case id := <-marked:
		require.Equal(t, place.ID, id)
	case <-ctx.Done():
		t.Fatal("the submission was never noted")
	}
}

// Some places, Reddit among them, build their fields as web components.
func TestABrowserSignsInThroughWebComponents(t *testing.T) {
	s, places, _, _ := service(t)
	headless(t, s)
	got := make(chan url.Values, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /login", page(`<!doctype html><html><body><my-field data-type="text" data-label="Username"></my-field><my-field data-type="password" data-label="Password"></my-field><button>Log In</button>
<script>
  customElements.define('my-field', class extends HTMLElement {
    connectedCallback() {
      this.attachShadow({ mode: 'open' }).innerHTML = '<label>' + this.dataset.label + ' <input type="' + this.dataset.type + '"></label>'
    }
  })
  const timer = setInterval(() => {
    const [user, pass] = [...document.querySelectorAll('my-field')].map((f) => f.shadowRoot.querySelector('input').value)
    if (!user || !pass) return
    clearInterval(timer)
    fetch('/in', { method: 'POST', body: new URLSearchParams({ user, pass }) })
  }, 100)
</script></body></html>`))
	mux.HandleFunc("POST /in", func(_ http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		got <- r.PostForm
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	place, err := places.Save(ctx, directory.Input{Name: "Cộng đồng thử", URL: srv.URL + "/login"})
	require.NoError(t, err)
	_, err = places.SaveAccount(ctx, "s1", directory.AccountInput{DirectoryID: place.ID, Login: "doigio", Password: "Mat-khau-cu-1"})
	require.NoError(t, err)
	_, err = s.Open(ctx, ctx, site, place.ID, "", How{SignIn: true}, words)
	require.NoError(t, err)
	select {
	case form := <-got:
		require.Equal(t, "doigio", form.Get("user"))
		require.Equal(t, "Mat-khau-cu-1", form.Get("pass"))
	case <-ctx.Done():
		t.Fatal("the fields inside the components stayed empty")
	}
}

const autoPage = `<!doctype html><html lang="en"><body>
<form action="/news" method="post"><input type="email" name="news" placeholder="Email"><button>Subscribe</button></form>
<form action="/done" method="post">
  <label>Name <input name="name" required></label>
  <label>Email <input name="email" type="email" required></label>
  <label>Password <input name="pass" type="password" required></label>
  <label>Confirm password <input name="pass2" type="password" required></label>
  EXTRA
  <div><input type="checkbox" name="terms" required> <span>I have read and accept the terms and conditions.</span></div>
  <div><input type="checkbox" name="offers"> <span>I agree to stay up to date with partner product updates.</span></div>
  <button>BUTTON</button>
</form></body></html>`

// auto runs the page with AutoSend on or off and returns what was posted, or nil.
func auto(t *testing.T, on bool, extra, button, answer string, wait time.Duration) (form url.Values, posts int, state directory.State, joined bool) {
	t.Helper()
	s, places, _, _ := service(t)
	headless(t, s)
	got := make(chan url.Values, 8)
	mux := http.NewServeMux()
	body := strings.NewReplacer("EXTRA", extra, "BUTTON", button).Replace(autoPage)
	mux.HandleFunc("GET /{$}", page(body))
	mux.HandleFunc("POST /done", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		got <- r.PostForm
		if answer == "" {
			http.Redirect(w, r, "/", http.StatusSeeOther) // refused: the same form again
			return
		}
		page(answer)(w, r)
	})
	mux.HandleFunc("POST /news", func(http.ResponseWriter, *http.Request) { t.Error("the newsletter was sent") })
	srv := httptest.NewServer(mux)
	defer srv.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	require.NoError(t, places.SaveProfile(ctx, "s1", directory.Profile{Email: "lan@doigio.vn"}))
	place, err := places.Save(ctx, directory.Input{Name: "Danh bạ thử", URL: srv.URL + "/"})
	require.NoError(t, err)
	_, err = s.Open(ctx, ctx, site, place.ID, "", How{Auto: on}, words)
	require.NoError(t, err)
	time.Sleep(wait)
	for {
		select {
		case f := <-got:
			form = f
			posts++
			continue
		default:
		}
		break
	}
	m, err := places.Mark(ctx, "s1", place.ID)
	require.NoError(t, err)
	list, err := places.Accounts(ctx, "s1", place.ID)
	require.NoError(t, err)
	require.Len(t, list, 1)
	return form, posts, m.State, list[0].Joined
}

func TestTheAppSendsTheFormWhenAskedTo(t *testing.T) {
	t.Parallel()
	form, posts, state, joined := auto(t, true, "", "Register", "<h1>Thank you</h1>", 14*time.Second)
	require.Equal(t, 1, posts)
	require.Equal(t, "Xưởng Đồi Gió", form.Get("name"), "without a contact, the name of the website")
	require.Equal(t, "lan@doigio.vn", form.Get("email"))
	require.Equal(t, form.Get("pass"), form.Get("pass2"))
	require.Equal(t, "on", form.Get("terms"))
	require.NotContains(t, form, "offers", "news and offers are never agreed to")
	require.Equal(t, directory.Sent, state)
	require.True(t, joined)
}

func TestTheAppSendsNothingItShouldNot(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		on            bool
		extra, button string
	}{
		"off":            {false, "", "Register"},
		"a CAPTCHA":      {true, `<div class="g-recaptcha" style="width:300px;height:78px">box</div>`, "Register"},
		"a picture code": {true, `<label>Captcha code <input name="captcha"></label>`, "Register"},
		"to pay":         {true, "", "Register for $49"},
		"an empty field": {true, `<label>Tax number <input name="tax" required></label>`, "Register"},
		"an open choice": {true, `<label><input type="radio" name="plan" value="a"> Free</label><label><input type="radio" name="plan" value="b"> Pro</label>`, "Register"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, posts, state, joined := auto(t, c.on, c.extra, c.button, "ok", 10*time.Second)
			require.Zero(t, posts)
			require.NotEqual(t, directory.Sent, state)
			require.False(t, joined, "the account is not at the place yet")
		})
	}
}

func TestARefusedFormIsSentOnce(t *testing.T) {
	t.Parallel()
	_, posts, state, joined := auto(t, true, "", "Register", "", 18*time.Second)
	require.Equal(t, 1, posts)
	require.NotEqual(t, directory.Sent, state, "the place did not take it")
	require.False(t, joined)
}

// A sign-in form in the head of the page does not keep the app from the way to sign up.
func TestSigningUpLeavesTheSignInFormAlone(t *testing.T) {
	s, places, _, _ := service(t)
	headless(t, s)
	reached := make(chan struct{}, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", page(`<!doctype html><html><body><form action="/in" method="post"><input name="user" placeholder="Username"><input type="password" name="pass"><button>Log in</button></form><a href="/add">Add a business</a> <a href="/register">Register</a></body></html>`))
	// Adding a business needs an account: the place shows its sign-in page.
	mux.HandleFunc("GET /add", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/login", http.StatusSeeOther) })
	mux.HandleFunc("GET /login", page(`<!doctype html><html><body><form action="/in" method="post"><input name="user" placeholder="Username"><input type="password" name="pass"><button>Log in</button></form><a href="/add">Add a business</a> <a href="/register">Register</a></body></html>`))
	mux.HandleFunc("GET /register", func(http.ResponseWriter, *http.Request) { reached <- struct{}{} })
	srv := httptest.NewServer(mux)
	defer srv.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	require.NoError(t, places.SaveProfile(ctx, "s1", directory.Profile{Email: "lan@doigio.vn"}))
	place, err := places.Save(ctx, directory.Input{Name: "Diễn đàn thử", URL: srv.URL + "/"})
	require.NoError(t, err)
	_, err = s.Open(ctx, ctx, site, place.ID, "", How{}, words)
	require.NoError(t, err)
	select {
	case <-reached:
	case <-ctx.Done():
		t.Fatal("stayed at the sign-in form")
	}
}

func TestARealBrowserFillsTheForm(t *testing.T) {
	s, places, _, _ := service(t)
	headless(t, s)
	posted := make(chan map[string][]string, 1)
	logoSize := make(chan int64, 1)
	mux := http.NewServeMux()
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

	marked := make(chan string, 1)
	s.Changed = func(id string) { marked <- id }

	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	pic := logo(t)
	require.NoError(t, places.SaveProfile(ctx, "s1", directory.Profile{Short: "Cà phê rang xay.", Long: "Xưởng rang cà phê ở Đà Lạt.", Email: "lan@doigio.vn", LogoPath: pic}))
	place, err := places.Save(ctx, directory.Input{Name: "Danh bạ thử", URL: srv.URL + "/"})
	require.NoError(t, err)

	got, err := s.Open(ctx, ctx, site, place.ID, "", How{}, words)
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
