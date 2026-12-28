// Package rules reads the source of the app and checks the promises that no single package
// can keep alone: nothing is sent by itself, and nothing leaves the computer unseen.
//
// Three places write to other computers: the WordPress sender, for one reviewed post; the
// SEOAIO client, for signing in, sending reviewed links, asking the price of a post and having
// it written after a review, and signing out; and the sender to the places of the catalog, for
// one reviewed post and for connecting an account. Each acts when the person asks. A new place
// needs a new line below, on purpose.
//
// Four places start programs: the window, to show a folder; the update, which
// has macOS check the signature of a new release and starts the release once it is in place,
// when the person pressed "Cập nhật ngay"; and the browser of SEOAIO, a Chrome or Edge with a
// profile of its own, when the person asks the app to fill in the form of a place; and the AI
// tools of the person, Claude Code, Cursor and Antigravity, to ask who is signed in, to sign in
// and to write one text when the person asks. A tool sends that text to its maker by itself;
// the app has no key of it and never reads one. The app
// reaches that browser only on this computer, through its DevTools, and fills in one
// place at a time: the one the person chose. The person sends the form, unless they turned
// AutoSend on; then the page script does, once, after a countdown they can stop. A CAPTCHA and
// anything to pay stay for the person either way.
package rules

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"seoaio/desktop/internal/directory"
)

const root = "../.."

// source calls visit for every Go file that becomes part of the app.
func source(t *testing.T, visit func(path string, file *ast.File)) {
	t.Helper()
	files := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && slices.Contains([]string{"frontend", "build", "wptest", "secrettest", "storetest"}, d.Name()):
			return filepath.SkipDir // the interface and the helpers of tests
		case d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go"):
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		files++
		visit(filepath.ToSlash(rel), file)
		return err
	})
	require.NoError(t, err)
	require.Greater(t, files, 20, "the walk found the source")
}

// names returns every "package.Name" the file uses.
func names(file *ast.File) []string {
	var out []string
	ast.Inspect(file, func(n ast.Node) bool {
		if s, ok := n.(*ast.SelectorExpr); ok {
			if x, ok := s.X.(*ast.Ident); ok {
				out = append(out, x.Name+"."+s.Sel.Name)
			}
		}
		return true
	})
	return out
}

func imports(file *ast.File) []string {
	var out []string
	for _, i := range file.Imports {
		path, _ := strconv.Unquote(i.Path.Value)
		out = append(out, path)
	}
	return out
}

// Whatever could reach another computer, or wait and act later, has its places or none.
func TestWhereTheAppMayAct(t *testing.T) {
	const sender, account, network, window = "internal/wordpress/wordpress.go", "internal/seoaio/api.go", "internal/guard/guard.go", "internal/bridge/host.go"
	const places = "internal/publish/send.go"
	// Checks the new app with codesign and spctl, and starts it.
	const updater = "internal/update/system.go"
	// Only the sign-in to SEOAIO listens, on 127.0.0.1 and for one answer of the browser.
	const callback = "internal/seoaio/signin.go"
	// Starts the browser of SEOAIO and talks to its DevTools on 127.0.0.1.
	// Starts the AI tools that the person installed.
	const tools = "internal/assistant/run.go"
	const browserStart, devtools = "internal/browser/launch.go", "internal/browser/devtools.go"
	none := []string{}
	watch := map[string][]string{
		"http.MethodPost": {sender, account, places}, "http.MethodPut": none, "http.MethodPatch": none, "http.MethodDelete": {account},
		"http.Client": {network}, "http.Transport": {network}, "net.Dialer": {network},
		"http.DefaultClient": none, "http.DefaultTransport": none, "http.Get": none, "http.Head": none, "http.Post": none, "http.PostForm": none,
		"net.Dial": none, "net.DialTimeout": none, "tls.Dial": none,
		"net.ListenConfig": {callback}, "http.Server": {callback}, "net.Listen": none, "net.ListenTCP": none, "net.ListenPacket": none,
		"http.ListenAndServe": none, "http.ListenAndServeTLS": none, "http.Serve": none,
		"exec.CommandContext": {window, updater, browserStart, tools}, "exec.Command": none, "os.StartProcess": none,
		"websocket.Dialer": {devtools}, "websocket.DefaultDialer": none,
		"time.NewTicker": none, "time.Tick": none, "time.NewTimer": none, "time.After": none, "time.AfterFunc": none, "time.Sleep": none,
	}
	used := map[string]bool{}
	source(t, func(path string, file *ast.File) {
		for _, name := range names(file) {
			place, watched := watch[name]
			if !watched {
				continue
			}
			used[name] = true
			// These are also types that functions hand around.
			if name == "http.Client" && !makes(file, "http", "Client") {
				continue
			}
			require.Contains(t, place, path, "%s is used here", name)
		}
	})
	require.True(t, used["http.MethodPost"] && used["http.Client"] && used["net.ListenConfig"], "the names are still the right ones")
}

// makes reports whether the file builds a value of the type.
func makes(file *ast.File, pkg, name string) bool {
	found := false
	ast.Inspect(file, func(n ast.Node) bool {
		if c, ok := n.(*ast.CompositeLit); ok {
			if s, ok := c.Type.(*ast.SelectorExpr); ok && s.Sel.Name == name {
				x, _ := s.X.(*ast.Ident)
				found = found || x != nil && x.Name == pkg
			}
		}
		return true
	})
	return found
}

// A client that may write exists only where the person acts: inside the senders, which
// demand a ticket, and in signing in and out of SEOAIO.
func TestOnlySendWrites(t *testing.T) {
	writers := []string{}
	source(t, func(path string, file *ast.File) {
		for _, d := range file.Decls {
			f, ok := d.(*ast.FuncDecl)
			if !ok {
				continue
			}
			ast.Inspect(f, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.SelectorExpr:
					if n.Sel.Name == "MethodPost" || n.Sel.Name == "MethodDelete" {
						writers = append(writers, path+" "+f.Name.Name)
					}
				case *ast.CallExpr:
					if fun, ok := n.Fun.(*ast.Ident); ok && fun.Name == "client" && len(n.Args) == 2 {
						if arg, ok := n.Args[1].(*ast.Ident); !ok || arg.Name != "false" {
							writers = append(writers, path+" "+f.Name.Name)
						}
					}
				case *ast.KeyValueExpr:
					if key, ok := n.Key.(*ast.Ident); ok && key.Name == "Writes" {
						writers = append(writers, path+" "+f.Name.Name)
					}
				}
				return true
			})
		}
	})
	slices.Sort(writers)
	require.Equal(t, []string{
		"internal/publish/net.go client",         // passes the way to write on
		"internal/publish/send.go Send",          // one reviewed post, with a ticket
		"internal/publish/send.go SignIn",        // the account the person connects: a password swapped for a key, a Telegraph account
		"internal/publish/send.go deliver",       // the requests of these two
		"internal/seoaio/api.go AddLinks",        // reviewed links, with a ticket
		"internal/seoaio/api.go EstimateDraft",   // the price of a post the person chose; changes nothing
		"internal/seoaio/api.go Exchange",        // the code the person agreed to in the browser
		"internal/seoaio/api.go SignOut",         // gives the key back when the person signs out
		"internal/seoaio/api.go WriteDraft",      // a reviewed post to write, with a ticket
		"internal/seoaio/api.go client",          // passes the way to write on
		"internal/wordpress/wordpress.go Send",   // the way to write is asked for once
		"internal/wordpress/wordpress.go client", // and passed on
	}, slices.Compact(writers))
}

// The parts that only prepare texts or open the browser have no way to the network.
func TestPartsWithoutNetwork(t *testing.T) {
	source(t, func(path string, file *ast.File) {
		for _, part := range []string{"internal/directory/", "internal/register/", "internal/confirm/", "internal/store/", "internal/settings/", "internal/secret/", "internal/adopt/", "internal/markup/", "internal/assistant/"} {
			if strings.HasPrefix(path, part) {
				require.NotContains(t, imports(file), "net/http", path)
				require.NotContains(t, imports(file), "net", path)
			}
		}
	})
}

// The interface has no connection of its own: everything goes through the Go side.
func TestInterfaceHasNoNetwork(t *testing.T) {
	forbidden := regexp.MustCompile(`\bfetch\(|XMLHttpRequest|sendBeacon|WebSocket|EventSource|<form[^>]*action|localStorage|sessionStorage|indexedDB|BrowserOpenURL|window\.open`)
	files := 0
	err := filepath.WalkDir(filepath.Join(root, "frontend", "src"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.Contains(filepath.Ext(path), ".ts") {
			return err
		}
		text, err := os.ReadFile(path)
		files++
		require.Empty(t, forbidden.FindString(string(text)), path)
		return err
	})
	require.NoError(t, err)
	require.Greater(t, files, 20)
}

func messages(t *testing.T, language string) map[string]string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(root, "frontend", "src", "messages", language+".json"))
	require.NoError(t, err)
	out := map[string]string{}
	require.NoError(t, json.Unmarshal(text, &out))
	return out
}

// Every error and category of the Go side has a text in both languages.
func TestTextsForEverythingGoReports(t *testing.T) {
	need := map[string]bool{}
	source(t, func(_ string, file *ast.File) {
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			if s, ok := call.Fun.(*ast.SelectorExpr); ok && s.Sel.Name == "New" {
				if x, ok := s.X.(*ast.Ident); ok && x.Name == "fault" {
					if code, ok := call.Args[0].(*ast.BasicLit); ok {
						text, _ := strconv.Unquote(code.Value)
						need["error."+text] = true
					}
				}
			}
			return true
		})
	})
	require.Greater(t, len(need), 50)
	for _, c := range directory.Categories {
		need["dirs.category."+c] = true
	}
	for _, language := range []string{"vi", "en"} {
		have := messages(t, language)
		for key := range need {
			require.NotEmpty(t, have[key], "%s: %s", language, key)
		}
	}
}

// Both languages say the same things with the same values filled in.
func TestLanguagesMatch(t *testing.T) {
	vi, en := messages(t, "vi"), messages(t, "en")
	place := regexp.MustCompile(`\{\d\}`)
	values := func(text string) []string {
		found := place.FindAllString(text, -1)
		slices.Sort(found)
		return slices.Compact(found)
	}
	require.Len(t, en, len(vi))
	for key, text := range vi {
		require.NotEmpty(t, strings.TrimSpace(text), key)
		require.NotEmpty(t, strings.TrimSpace(en[key]), key)
		require.Equal(t, values(text), values(en[key]), key)
	}
}
