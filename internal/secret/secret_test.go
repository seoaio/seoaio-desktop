package secret

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/zalando/go-keyring"

	"seoaio/desktop/internal/fault"
)

func TestTextHidesItself(t *testing.T) {
	p := NewText("abcd-efgh")
	holder := struct{ P Text }{p}
	raw, err := json.Marshal(holder)
	require.NoError(t, err)
	var log bytes.Buffer
	slog.New(slog.NewTextHandler(&log, nil)).Info("x", "p", p, "h", holder)
	for _, out := range []string{fmt.Sprint(p), fmt.Sprintf("%v %+v %#v %s %q", p, holder, holder, p, p), string(raw), log.String()} {
		require.NotContains(t, out, "abcd-efgh")
		require.Contains(t, out, hidden)
	}
	require.Equal(t, "abcd-efgh", p.Reveal())
}

// MockInit replaces the real keychain inside this test process.
func TestKeychain(t *testing.T) {
	keyring.MockInit()
	var k Keychain
	_, err := k.Get("a")
	require.Equal(t, "secret.missing", fault.CodeOf(err))
	require.NoError(t, k.Set("a", NewText("one")))
	got, err := k.Get("a")
	require.NoError(t, err)
	require.Equal(t, "one", got.Reveal())
	require.NoError(t, k.Delete("a"))
	require.NoError(t, k.Delete("a"))

	keyring.MockInitWithError(keyring.ErrUnsupportedPlatform)
	require.Equal(t, "secret.unavailable", fault.CodeOf(k.Set("a", NewText("one"))))
}
