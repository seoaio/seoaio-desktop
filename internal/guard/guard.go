// Package guard builds the only HTTP clients of the app. They refuse private networks and,
// unless told otherwise, every request that could change something.
package guard

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"syscall"
	"time"
)

// Errors that callers turn into messages.
var (
	ErrPrivate  = errors.New("address is not public")
	ErrNotLocal = errors.New("address is not local")
	ErrTooLarge = errors.New("response too large")
	ErrReadOnly = errors.New("this client only reads")
)

// Agent names the app in its requests. It says nothing about the person.
const Agent = "SEOAIO-Desktop/1.0"

const maxRedirects = 5

// Options of a client.
type Options struct {
	Timeout time.Duration
	// LocalHosts are "host:port" pairs that the person allowed although they are on this
	// computer or in the local network. They must be there: the permission also covers plain
	// http, which is no way to send a password over the internet.
	LocalHosts []string
	// Writes lets POST requests through. Only the WordPress sender sets it.
	Writes bool
	// StayPut stops at redirects, so that a request never ends up somewhere else.
	StayPut bool
}

// NewClient returns a client for one task. The address is checked when the connection is
// made, after the name was resolved, so a name that points to a private address is refused.
func NewClient(o Options) *http.Client {
	public := &net.Dialer{Timeout: 10 * time.Second, Control: control(IsPublic, ErrPrivate)}
	local := &net.Dialer{Timeout: 10 * time.Second, Control: control(isLocal, ErrNotLocal)}
	transport := &http.Transport{
		// No proxy: a proxy would hide the real destination from the check above.
		Proxy: nil,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			if slices.Contains(o.LocalHosts, strings.ToLower(address)) {
				return local.DialContext(ctx, network, address)
			}
			return public.DialContext(ctx, network, address)
		},
		ForceAttemptHTTP2:     true,
		MaxIdleConnsPerHost:   2,
		IdleConnTimeout:       10 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: o.Timeout,
	}
	return &http.Client{
		Timeout:   o.Timeout,
		Transport: gate{next: transport, writes: o.Writes},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			switch {
			case o.StayPut:
				return http.ErrUseLastResponse
			case len(via) >= maxRedirects:
				return errors.New("too many redirects")
			case req.URL.Scheme != "http" && req.URL.Scheme != "https":
				return ErrPrivate
			}
			return nil
		},
	}
}

// DialLoopback connects only to this computer itself: the DevTools of the browser that SEOAIO
// opened. The address is checked after the name was resolved, as for the other clients.
func DialLoopback(ctx context.Context, network, address string) (net.Conn, error) {
	d := &net.Dialer{Timeout: 10 * time.Second, Control: control(func(ip netip.Addr) bool { return ip.Unmap().IsLoopback() }, ErrNotLocal)}
	return d.DialContext(ctx, network, address)
}

// gate refuses requests that change something and names the app in all others.
type gate struct {
	next   http.RoundTripper
	writes bool
}

func (g gate) RoundTrip(r *http.Request) (*http.Response, error) {
	if !g.writes && r.Method != http.MethodGet && r.Method != http.MethodHead {
		return nil, ErrReadOnly
	}
	r = r.Clone(r.Context())
	r.Header.Set("User-Agent", Agent)
	return g.next.RoundTrip(r)
}

// CloseIdleConnections lets http.Client.CloseIdleConnections reach the transport.
func (g gate) CloseIdleConnections() {
	if t, ok := g.next.(*http.Transport); ok {
		t.CloseIdleConnections()
	}
}

func control(allowed func(netip.Addr) bool, refusal error) func(string, string, syscall.RawConn) error {
	return func(_, address string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return fmt.Errorf("split address: %w", err)
		}
		ip, err := netip.ParseAddr(host)
		if err != nil {
			return fmt.Errorf("parse address: %w", err)
		}
		if !allowed(ip) {
			return refusal
		}
		return nil
	}
}

// Special ranges that IsGlobalUnicast counts as normal addresses.
var reserved = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"), netip.MustParsePrefix("100::/64"),
	netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2002::/16"),
}

// IsPublic reports whether ip is a normal internet address.
func IsPublic(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return false
	}
	return !slices.ContainsFunc(reserved, func(p netip.Prefix) bool { return p.Contains(ip) })
}

// isLocal leaves out link-local addresses: cloud machines answer there with their keys.
func isLocal(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.IsLoopback() || ip.IsPrivate()
}

// ParseURL accepts only absolute http(s) addresses without a name and password in them.
func ParseURL(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, fmt.Errorf("parse address: %w", err)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
		return nil, errors.New("address must start with http(s) and hold no password")
	}
	return u, nil
}

// HostPort names the server of an address the way the dialer sees it.
func HostPort(u *url.URL) string {
	port := u.Port()
	if port == "" {
		port = "443"
		if u.Scheme == "http" {
			port = "80"
		}
	}
	return net.JoinHostPort(strings.ToLower(u.Hostname()), port)
}

// ReadLimited reads at most limit bytes and fails when there is more.
func ReadLimited(r io.Reader, limit int64) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, fmt.Errorf("read body: %w", err)
	}
	if int64(len(body)) > limit {
		return nil, ErrTooLarge
	}
	return body, nil
}
