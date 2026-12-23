package browser

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"

	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/guard"
)

func TestFindTakesTheFirstInstalledBrowser(t *testing.T) {
	env := func(k string) string {
		return map[string]string{"HOME": "/Users/lan", "ProgramFiles": `C:\Program Files`, "LocalAppData": `C:\Users\lan\AppData\Local`}[k]
	}
	have := func(paths ...string) func(string) bool {
		return func(p string) bool { return slices.Contains(paths, p) }
	}
	none := func(string) (string, error) { return "", errors.New("not found") }

	p, err := find("darwin", env, have("/Users/lan/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge"), none)
	require.NoError(t, err)
	require.Equal(t, Program{Name: "Microsoft Edge", Path: "/Users/lan/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge"}, p)
	p, err = find("darwin", env, have("/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", "/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge"), none)
	require.NoError(t, err)
	require.Equal(t, "Google Chrome", p.Name, "Chrome first")

	p, err = find("windows", env, have(`C:\Program Files\Microsoft\Edge\Application\msedge.exe`), none)
	require.NoError(t, err)
	require.Equal(t, "Microsoft Edge", p.Name)

	look := func(name string) (string, error) {
		if name == "chromium" {
			return "/usr/bin/chromium", nil
		}
		return "", errors.New("not found")
	}
	p, err = find("linux", env, have("/usr/bin/chromium"), look)
	require.NoError(t, err)
	require.Equal(t, Program{Name: "Chromium", Path: "/usr/bin/chromium"}, p)

	_, err = find("linux", env, have(), none)
	require.Equal(t, "browser.none", fault.CodeOf(err))
}

func TestActivePortIsReadFromTheProfile(t *testing.T) {
	dir := t.TempDir()
	_, err := activePort(dir)
	require.Error(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "DevToolsActivePort"), []byte("54321\n/devtools/browser/abc-123\n"), 0o600))
	address, err := activePort(dir)
	require.NoError(t, err)
	require.Equal(t, "ws://127.0.0.1:54321/devtools/browser/abc-123", address)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "DevToolsActivePort"), []byte("54321\n/elsewhere\n"), 0o600))
	_, err = activePort(dir)
	require.Error(t, err)
}

// devtools is a fake DevTools: it answers each command with the given function and can send
// events.
func devtools(t *testing.T, answer func(m message) message) (string, chan message) {
	t.Helper()
	send := make(chan message, 4)
	up := websocket.Upgrader{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = ws.Close() }()
		var writing sync.Mutex // one writer at a time, as the app does
		write := func(m message) {
			writing.Lock()
			defer writing.Unlock()
			_ = ws.WriteJSON(m)
		}
		go func() {
			for m := range send {
				write(m)
			}
		}()
		for {
			var m message
			if ws.ReadJSON(&m) != nil {
				return
			}
			if m.Method == "Close.now" {
				return
			}
			write(answer(m))
		}
	}))
	t.Cleanup(srv.Close)
	return "ws" + strings.TrimPrefix(srv.URL, "http") + "/devtools/browser/x", send
}

func TestCallsGetTheirAnswersAndEventsArrive(t *testing.T) {
	address, send := devtools(t, func(m message) message {
		if m.Method == "Broken.call" {
			return message{ID: m.ID, Exception: &struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			}{-32000, "no such thing"}}
		}
		return message{ID: m.ID, Result: json.RawMessage(`{"method":"` + m.Method + `","session":"` + m.Session + `"}`)}
	})
	events := make(chan Event, 1)
	c, err := dial(t.Context(), address, func(e Event) { events <- e })
	require.NoError(t, err)
	defer func() { _ = c.close() }()

	var got struct{ Method, Session string }
	require.NoError(t, c.call(t.Context(), "s1", "Page.navigate", map[string]any{"url": "https://x.vn"}, &got))
	require.Equal(t, "Page.navigate", got.Method)
	require.Equal(t, "s1", got.Session)
	require.ErrorContains(t, c.call(t.Context(), "", "Broken.call", nil, nil), "no such thing")

	send <- message{Session: "s1", Method: "Runtime.bindingCalled", Params: json.RawMessage(`{"name":"b","payload":"{}"}`)}
	select {
	case e := <-events:
		require.Equal(t, Event{Session: "s1", Method: "Runtime.bindingCalled", Params: json.RawMessage(`{"name":"b","payload":"{}"}`)}, e)
	case <-time.After(5 * time.Second):
		t.Fatal("no event")
	}

	// When the browser goes away, every call ends at once.
	require.ErrorIs(t, c.call(t.Context(), "", "Close.now", nil, nil), ErrClosed)
	require.False(t, c.alive())
	require.ErrorIs(t, c.call(t.Context(), "", "Page.enable", nil, nil), ErrClosed)
}

func TestOnlyDevToolsOnThisComputer(t *testing.T) {
	for _, address := range []string{"ws://192.168.1.2:9222/devtools/browser/x", "wss://127.0.0.1:9222/x", "http://127.0.0.1:9222/", "ws://localhost.example:1/x"} {
		_, err := dial(t.Context(), address, nil)
		require.Error(t, err, address)
	}
	_, err := dial(t.Context(), "ws://10.0.0.1:9222/devtools/browser/x", nil)
	require.ErrorIs(t, err, guard.ErrNotLocal)
}

func TestBindingCallsReachTheirTab(t *testing.T) {
	b := &Browser{tabs: map[string]*Tab{}}
	told := make(chan string, 2)
	tab := &Tab{session: "s1", page: Page{Binding: "tell", Told: func(_ Files, p string) { told <- p }}, queue: make(chan string, 16)}
	b.tabs["s1"] = tab
	go tab.serve()

	b.event(Event{Session: "s1", Method: "Runtime.bindingCalled", Params: json.RawMessage(`{"name":"other","payload":"x"}`)})
	b.event(Event{Session: "s2", Method: "Runtime.bindingCalled", Params: json.RawMessage(`{"name":"tell","payload":"x"}`)})
	b.event(Event{Session: "s1", Method: "Runtime.bindingCalled", Params: json.RawMessage(`{"name":"tell","payload":"sent"}`)})
	require.Equal(t, "sent", <-told, "only the binding of the tab, from the tab")

	b.event(Event{Method: "Target.detachedFromTarget", Params: json.RawMessage(`{"sessionId":"s1"}`)})
	require.Empty(t, b.tabs)
	b.event(Event{Session: "s1", Method: "Runtime.bindingCalled", Params: json.RawMessage(`{"name":"tell","payload":"late"}`)})
	require.Empty(t, told, "a closed tab hears nothing")
}
