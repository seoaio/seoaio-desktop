package wordpress

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/secret"
	"seoaio/desktop/internal/website"
	"seoaio/desktop/internal/wordpress/wptest"
)

func access(s *wptest.Site) website.Access {
	return website.Access{URL: s.URL, Username: wptest.Username, Password: secret.NewText(wptest.Password), Local: true}
}

func TestPasswordNeedsHTTPSOrThisComputer(t *testing.T) {
	s := wptest.New(t)
	a := access(s)
	a.Local = false
	_, err := Client{}.WhoAmI(t.Context(), a)
	require.Equal(t, "website.needs_https", fault.CodeOf(err))
	require.Empty(t, s.Requests())
}

func TestPasswordDoesNotFollowRedirects(t *testing.T) {
	other := wptest.New(t)
	s := wptest.New(t)
	s.Answer = func(w http.ResponseWriter, _ wptest.Request) bool {
		w.Header().Set("Location", other.URL)
		w.WriteHeader(http.StatusMovedPermanently)
		return true
	}
	_, err := Client{}.WhoAmI(t.Context(), access(s))
	require.Equal(t, "wordpress.moved", fault.CodeOf(err))
	require.Empty(t, other.Requests())
}

func TestFindTagsComparesWholeNames(t *testing.T) {
	s := wptest.New(t)
	tags, err := Client{}.FindTags(t.Context(), access(s), []string{"seo", "SE", "R&D"})
	require.NoError(t, err)
	require.Equal(t, []Tag{{ID: 7, Name: "seo"}, {Name: "SE", New: true}, {Name: "R&D", New: true}}, tags)
	_, err = Client{}.FindTags(t.Context(), access(s), strings.Fields(strings.Repeat("x ", 21)))
	require.Equal(t, "post.too_many_tags", fault.CodeOf(err))
}

func TestErrorsHoldNoPassword(t *testing.T) {
	s := wptest.New(t)
	for _, answer := range []func(http.ResponseWriter, wptest.Request) bool{
		func(w http.ResponseWriter, _ wptest.Request) bool {
			w.WriteHeader(http.StatusInternalServerError)
			return true
		},
		func(w http.ResponseWriter, _ wptest.Request) bool { w.WriteHeader(http.StatusForbidden); return true },
		func(w http.ResponseWriter, _ wptest.Request) bool { _, _ = w.Write([]byte("no")); return true },
		func(w http.ResponseWriter, _ wptest.Request) bool { panic(http.ErrAbortHandler) },
	} {
		s.Answer = answer
		_, err := Client{}.WhoAmI(t.Context(), access(s))
		require.Error(t, err)
		require.NotEmpty(t, fault.CodeOf(err))
		require.NotContains(t, err.Error(), wptest.Password)
	}
}
