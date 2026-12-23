package guard

import (
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func server(t *testing.T, h http.HandlerFunc) (*httptest.Server, string) {
	t.Helper()
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	return s, s.Listener.Addr().String()
}

func ok(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) }

func TestIsPublic(t *testing.T) {
	for _, ip := range []string{"8.8.8.8", "2606:4700:4700::1111", "::ffff:1.1.1.1"} {
		require.True(t, IsPublic(netip.MustParseAddr(ip)), ip)
	}
	for _, ip := range []string{
		"127.0.0.1", "10.1.2.3", "172.16.0.1", "192.168.1.1", "169.254.169.254", "0.0.0.0", "100.64.0.1", "224.0.0.1", "255.255.255.255",
		"::1", "::", "fe80::1", "fc00::1", "::ffff:127.0.0.1", "::ffff:192.168.0.1", "64:ff9b::7f00:1", "2002:7f00:1::",
	} {
		require.False(t, IsPublic(netip.MustParseAddr(ip)), ip)
	}
}

func TestPrivateAddressesAreRefused(t *testing.T) {
	s, host := server(t, ok)
	_, port, _ := strings.Cut(host, ":")
	c := NewClient(Options{Timeout: time.Second})
	// "localhost" shows that the check looks at the resolved address, not at the name.
	for _, address := range []string{s.URL, "http://localhost:" + port, "http://[::1]:" + port} {
		_, err := c.Get(address)
		require.ErrorIs(t, err, ErrPrivate, address)
	}
}

func TestAllowedLocalSite(t *testing.T) {
	other, _ := server(t, ok)
	s, host := server(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/away" {
			http.Redirect(w, r, other.URL, http.StatusFound)
			return
		}
		ok(w, r)
	})
	c := NewClient(Options{Timeout: time.Second, LocalHosts: []string{host}})
	resp, err := c.Get(s.URL)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	// The permission is for one server only, also when that server points to another one.
	_, err = c.Get(s.URL + "/away")
	require.ErrorIs(t, err, ErrPrivate)
}

func TestLocalPermissionDoesNotCoverTheInternet(t *testing.T) {
	check := control(isLocal, ErrNotLocal)
	require.NoError(t, check("tcp", "192.168.1.20:80", nil))
	require.ErrorIs(t, check("tcp", "8.8.8.8:80", nil), ErrNotLocal)
	require.ErrorIs(t, check("tcp", "169.254.169.254:80", nil), ErrNotLocal)
}

func TestReadersCannotWrite(t *testing.T) {
	calls := 0
	s, host := server(t, func(http.ResponseWriter, *http.Request) { calls++ })
	c := NewClient(Options{Timeout: time.Second, LocalHosts: []string{host}})
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		req, err := http.NewRequest(method, s.URL, strings.NewReader("x"))
		require.NoError(t, err)
		_, err = c.Do(req)
		require.ErrorIs(t, err, ErrReadOnly)
	}
	require.Zero(t, calls)
}

func TestStayPutDoesNotFollow(t *testing.T) {
	s, host := server(t, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/else", http.StatusFound) })
	resp, err := NewClient(Options{Timeout: time.Second, LocalHosts: []string{host}, StayPut: true}).Get(s.URL)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	require.Equal(t, http.StatusFound, resp.StatusCode)
}

func TestParseURL(t *testing.T) {
	for _, raw := range []string{"", "example.com", "ftp://example.com", "file:///etc/passwd", "javascript:alert(1)", "https://user:pass@example.com", "https://"} {
		_, err := ParseURL(raw)
		require.Error(t, err, raw)
	}
}

func TestHostPort(t *testing.T) {
	for raw, want := range map[string]string{"https://A.test/x": "a.test:443", "http://a.test": "a.test:80", "http://a.test:8080": "a.test:8080"} {
		u, err := url.Parse(raw)
		require.NoError(t, err)
		require.Equal(t, want, HostPort(u))
	}
}

func TestReadLimited(t *testing.T) {
	_, err := ReadLimited(strings.NewReader("12345"), 4)
	require.ErrorIs(t, err, ErrTooLarge)
	got, err := ReadLimited(strings.NewReader("1234"), 4)
	require.NoError(t, err)
	require.Equal(t, "1234", string(got))
}

func TestDialLoopbackStaysOnThisComputer(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = l.Close() }()
	c, err := DialLoopback(t.Context(), "tcp", l.Addr().String())
	require.NoError(t, err)
	require.NoError(t, c.Close())

	_, err = DialLoopback(t.Context(), "tcp", "93.184.215.14:443")
	require.ErrorIs(t, err, ErrNotLocal)
	_, err = DialLoopback(t.Context(), "tcp", "192.168.1.10:9222")
	require.ErrorIs(t, err, ErrNotLocal, "the local network is not this computer")
}
