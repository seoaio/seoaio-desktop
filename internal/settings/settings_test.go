package settings

import (
	"testing"

	"github.com/stretchr/testify/require"

	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/store/storetest"
)

func TestSettings(t *testing.T) {
	db, _ := storetest.Open(t)
	s := &Service{DB: db}
	for _, key := range []string{"LC_ALL", "LC_MESSAGES"} {
		t.Setenv(key, "")
	}
	for lang, want := range map[string]string{"": "vi", "vi_VN.UTF-8": "vi", "en_US.UTF-8": "en", "C.UTF-8": "vi"} {
		t.Setenv("LANG", lang)
		got, err := s.Get(t.Context())
		require.NoError(t, err)
		require.Equal(t, Settings{Language: want, Theme: "system"}, got)
	}
	want := Settings{Language: "en", Theme: "dark", AutoSend: true}
	require.NoError(t, s.Save(t.Context(), want))
	got, err := s.Get(t.Context())
	require.NoError(t, err)
	require.Equal(t, want, got)
	require.Equal(t, "settings.unknown", fault.CodeOf(s.Save(t.Context(), Settings{Language: "xx", Theme: "dark"})))
}
