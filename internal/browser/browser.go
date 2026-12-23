package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"seoaio/desktop/internal/fault"
)

// startTime is how long a browser may take to open.
const startTime = 30 * time.Second

// Page is a place to open in a new tab, with the script that helps there.
type Page struct {
	URL string
	// Script runs in every document of the tab, in a world of its own: the page cannot read
	// it, and it reaches nothing but the page.
	Script string
	// World names that world; Binding is the function it calls to tell the app something.
	World   string
	Binding string
	// Told receives what the script tells, in the order it comes.
	Told func(files Files, payload string)
}

// Files puts files of this computer into the file fields of a tab.
type Files interface {
	SetFile(ctx context.Context, selector, path string) error
}

// Browser is the browser of SEOAIO, with its profile in Dir. The zero Find uses Find.
type Browser struct {
	Dir  string
	Find func() (Program, error)
	// Extra are flags for the tests: a browser without a window.
	Extra []string

	mu      sync.Mutex
	conn    *conn
	program Program
	tabs    map[string]*Tab // by session
	// exited closes when the browser this Browser started ends.
	exited <-chan struct{}
}

// Tab is one tab the app opened.
type Tab struct {
	b       *Browser
	conn    *conn
	session string
	target  string
	page    Page
	queue   chan string
	closed  bool // guarded by the mutex of the browser
}

// Open shows the page in a new tab of the browser, which it starts when it is not open yet.
func (b *Browser) Open(ctx context.Context, page Page) (Program, error) {
	c, p, err := b.connect(ctx)
	if err != nil {
		return Program{}, err
	}
	var target struct {
		TargetID string `json:"targetId"`
	}
	if err := c.call(ctx, "", "Target.createTarget", map[string]any{"url": "about:blank"}, &target); err != nil {
		return Program{}, fault.New("browser.lost").WithCause(err)
	}
	var attached struct {
		SessionID string `json:"sessionId"`
	}
	if err := c.call(ctx, "", "Target.attachToTarget", map[string]any{"targetId": target.TargetID, "flatten": true}, &attached); err != nil {
		return Program{}, fault.New("browser.lost").WithCause(err)
	}
	t := &Tab{b: b, conn: c, session: attached.SessionID, target: target.TargetID, page: page, queue: make(chan string, 16)}
	b.mu.Lock()
	b.tabs[t.session] = t
	b.mu.Unlock()
	go t.serve()

	s := t.session
	steps := []struct {
		method string
		params any
	}{
		{"Page.enable", nil},
		// The browser tells about the calls of the binding only with Runtime on.
		{"Runtime.enable", nil},
		{"Runtime.addBinding", map[string]any{"name": page.Binding, "executionContextName": page.World}},
		{"Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": page.Script, "worldName": page.World, "runImmediately": true}},
		{"Page.navigate", map[string]any{"url": page.URL}},
		{"Page.bringToFront", nil},
	}
	for _, step := range steps {
		if err := c.call(ctx, s, step.method, step.params, nil); err != nil {
			return Program{}, fault.New("browser.lost").WithCause(fmt.Errorf("%s: %w", step.method, err))
		}
	}
	return p, nil
}

// serve hands what the script tells to the page, one after the other.
func (t *Tab) serve() {
	for payload := range t.queue {
		if t.page.Told != nil {
			t.page.Told(t, payload)
		}
	}
}

// SetFile puts a file of this computer into the file field the selector finds in the tab.
func (t *Tab) SetFile(ctx context.Context, selector, path string) error {
	if info, err := os.Stat(path); err != nil || info.IsDir() {
		return fault.New("file.unreadable", path)
	}
	var doc struct {
		Root struct {
			NodeID int64 `json:"nodeId"`
		} `json:"root"`
	}
	if err := t.conn.call(ctx, t.session, "DOM.getDocument", map[string]any{"depth": 0}, &doc); err != nil {
		return err
	}
	var found struct {
		NodeID int64 `json:"nodeId"`
	}
	if err := t.conn.call(ctx, t.session, "DOM.querySelector", map[string]any{"nodeId": doc.Root.NodeID, "selector": selector}, &found); err != nil {
		return err
	}
	if found.NodeID == 0 {
		return errors.New("no such field")
	}
	return t.conn.call(ctx, t.session, "DOM.setFileInputFiles", map[string]any{"files": []string{path}, "nodeId": found.NodeID}, nil)
}

// connect reaches the browser of the profile: the one already open, or a new one.
func (b *Browser) connect(ctx context.Context) (*conn, Program, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.conn != nil && b.conn.alive() {
		return b.conn, b.program, nil
	}
	for _, t := range b.tabs {
		t.stop()
	}
	b.tabs = map[string]*Tab{}
	find := b.Find
	if find == nil {
		find = Find
	}
	p, err := find()
	if err != nil {
		return nil, Program{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, startTime)
	defer cancel()
	// A browser of the profile may still be open from an earlier start of the app.
	if address, err := activePort(b.Dir); err == nil {
		if c, err := dial(ctx, address, b.event); err == nil {
			b.conn, b.program = c, p
			return c, p, nil
		}
	}
	address, exited, err := launch(ctx, p, b.Dir, b.Extra)
	if err != nil {
		return nil, Program{}, err
	}
	b.exited = exited
	c, err := dial(ctx, address, b.event)
	if err != nil {
		return nil, Program{}, fault.New("browser.no_start", p.Name).WithCause(err)
	}
	b.conn, b.program = c, p
	return c, p, nil
}

// event passes what the script of a tab tells to the tab, and forgets tabs that closed.
func (b *Browser) event(e Event) {
	switch e.Method {
	case "Runtime.bindingCalled":
		var call struct {
			Name    string `json:"name"`
			Payload string `json:"payload"`
		}
		if json.Unmarshal(e.Params, &call) != nil {
			return
		}
		b.mu.Lock()
		defer b.mu.Unlock()
		if t := b.tabs[e.Session]; t != nil && !t.closed && call.Name == t.page.Binding {
			select {
			case t.queue <- call.Payload:
			default: // a page that tells too much is not listened to
			}
		}
	case "Target.detachedFromTarget":
		var gone struct {
			SessionID string `json:"sessionId"`
		}
		if json.Unmarshal(e.Params, &gone) != nil {
			return
		}
		b.mu.Lock()
		if t := b.tabs[gone.SessionID]; t != nil {
			delete(b.tabs, gone.SessionID)
			t.stop()
		}
		b.mu.Unlock()
	}
}

// stop ends the tab; the mutex of the browser is held.
func (t *Tab) stop() {
	if !t.closed {
		t.closed = true
		close(t.queue)
	}
}

// Close closes the browser: the tests end theirs. The app leaves it to the person.
func (b *Browser) Close(ctx context.Context) error {
	b.mu.Lock()
	c, exited := b.conn, b.exited
	b.mu.Unlock()
	if c == nil || !c.alive() {
		return nil
	}
	err := c.call(ctx, "", "Browser.close", nil, nil)
	if errors.Is(err, ErrClosed) {
		err = nil // it closed before it answered
	}
	err = errors.Join(err, c.close())
	if exited != nil {
		select { // its files are written once it ended
		case <-exited:
		case <-ctx.Done():
			err = errors.Join(err, ctx.Err())
		}
	}
	return err
}
