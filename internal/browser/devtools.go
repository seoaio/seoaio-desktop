package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"seoaio/desktop/internal/guard"
)

// maxMessage is the largest answer read from the browser.
const maxMessage = 16 << 20

// ErrClosed says that the connection to the browser ended: the person closed it.
var ErrClosed = errors.New("browser connection closed")

// Event is a message the browser sends by itself.
type Event struct {
	Session string
	Method  string
	Params  json.RawMessage
}

// conn is one connection to the DevTools of the browser: calls with their answers, and events.
type conn struct {
	ws     *websocket.Conn
	events func(Event)

	write   sync.Mutex
	mu      sync.Mutex
	next    int64
	waiting map[int64]chan answer
	done    chan struct{}
	err     error
}

type answer struct {
	Result json.RawMessage
	Err    error
}

type message struct {
	ID        int64           `json:"id,omitempty"`
	Session   string          `json:"sessionId,omitempty"`
	Method    string          `json:"method,omitempty"`
	Params    json.RawMessage `json:"params,omitempty"`
	Result    json.RawMessage `json:"result,omitempty"`
	Exception *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// dial connects to the DevTools at a ws:// address on this computer.
func dial(ctx context.Context, address string, events func(Event)) (*conn, error) {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "ws" {
		return nil, fmt.Errorf("not a DevTools address: %q", address)
	}
	if ip, err := netip.ParseAddr(u.Hostname()); err != nil || !ip.IsLoopback() {
		return nil, guard.ErrNotLocal
	}
	d := websocket.Dialer{NetDialContext: guard.DialLoopback, HandshakeTimeout: 10 * time.Second, Proxy: nil}
	ws, resp, err := d.DialContext(ctx, address, nil)
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	if err != nil {
		return nil, err
	}
	ws.SetReadLimit(maxMessage)
	c := &conn{ws: ws, events: events, waiting: map[int64]chan answer{}, done: make(chan struct{})}
	go c.read()
	return c, nil
}

func (c *conn) read() {
	var err error
	defer func() {
		c.mu.Lock()
		c.err = errors.Join(ErrClosed, err)
		for id, ch := range c.waiting {
			ch <- answer{Err: c.err}
			delete(c.waiting, id)
		}
		c.mu.Unlock()
		close(c.done)
	}()
	for {
		var m message
		if err = c.ws.ReadJSON(&m); err != nil {
			return
		}
		if m.ID == 0 {
			if c.events != nil && m.Method != "" {
				go c.events(Event{Session: m.Session, Method: m.Method, Params: m.Params})
			}
			continue
		}
		c.mu.Lock()
		ch := c.waiting[m.ID]
		delete(c.waiting, m.ID)
		c.mu.Unlock()
		if ch == nil {
			continue
		}
		if m.Exception != nil {
			ch <- answer{Err: fmt.Errorf("%s: %s", "devtools", m.Exception.Message)}
		} else {
			ch <- answer{Result: m.Result}
		}
	}
}

// call sends one command, to the browser or to a tab when session is set, and reads its
// answer into out.
func (c *conn) call(ctx context.Context, session, method string, params, out any) error {
	raw, err := json.Marshal(params)
	if err != nil {
		return err
	}
	if params == nil {
		raw = []byte("{}")
	}
	ch := make(chan answer, 1)
	c.mu.Lock()
	if c.err != nil {
		c.mu.Unlock()
		return c.err
	}
	c.next++
	id := c.next
	c.waiting[id] = ch
	c.mu.Unlock()

	c.write.Lock()
	err = c.ws.WriteJSON(message{ID: id, Session: session, Method: method, Params: raw})
	c.write.Unlock()
	if err != nil {
		c.forget(id)
		return errors.Join(ErrClosed, err)
	}
	select {
	case a := <-ch:
		if a.Err != nil || out == nil {
			return a.Err
		}
		return json.Unmarshal(a.Result, out)
	case <-ctx.Done():
		c.forget(id)
		return ctx.Err()
	}
}

func (c *conn) forget(id int64) {
	c.mu.Lock()
	delete(c.waiting, id)
	c.mu.Unlock()
}

// alive reports whether the connection still stands.
func (c *conn) alive() bool {
	select {
	case <-c.done:
		return false
	default:
		return true
	}
}

func (c *conn) close() error { return c.ws.Close() }
