package confirm

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"seoaio/desktop/internal/fault"
)

type letter struct{ To, Text string }

func code(t *testing.T, want string, err error) {
	t.Helper()
	require.Equal(t, want, fault.CodeOf(err), "%v", err)
}

func TestTokenBuysOneTicketForTheSameContent(t *testing.T) {
	d := NewDesk()
	seen := letter{"a.test", "hello"}
	token, err := d.Issue("a", seen)
	require.NoError(t, err)
	ticket, err := d.Redeem(token, seen)
	require.NoError(t, err)
	require.NoError(t, ticket.Spend(seen))
	code(t, "confirm.missing", ticket.Spend(seen)) // one ticket, one letter
	_, err = d.Redeem(token, seen)
	code(t, "confirm.missing", err) // one token, one ticket
}

func TestChangedContentOrDestinationVoidsTheToken(t *testing.T) {
	for _, now := range []letter{{"a.test", "hello!"}, {"b.test", "hello"}} {
		d := NewDesk()
		token, err := d.Issue("a", letter{"a.test", "hello"})
		require.NoError(t, err)
		_, err = d.Redeem(token, now)
		code(t, "confirm.changed", err)
		// Changing it back does not help: it has to be looked at again.
		_, err = d.Redeem(token, letter{"a.test", "hello"})
		code(t, "confirm.missing", err)
	}
}

func TestTokenExpires(t *testing.T) {
	d := NewDesk()
	now := time.Now()
	d.Now = func() time.Time { return now }
	token, err := d.Issue("a", "x")
	require.NoError(t, err)
	now = now.Add(Life + time.Second)
	_, err = d.Redeem(token, "x")
	code(t, "confirm.expired", err)
}

func TestNewReviewVoidsTheOlderToken(t *testing.T) {
	d := NewDesk()
	first, err := d.Issue("a", "x")
	require.NoError(t, err)
	other, err := d.Issue("b", "x")
	require.NoError(t, err)
	_, err = d.Issue("a", "x")
	require.NoError(t, err)
	_, err = d.Redeem(first, "x")
	code(t, "confirm.missing", err)
	_, err = d.Redeem(other, "x")
	require.NoError(t, err)
}

func TestInventedTokensAndTicketsAreWorthless(t *testing.T) {
	_, err := NewDesk().Redeem("", "x")
	code(t, "confirm.missing", err)
	_, err = NewDesk().Redeem("guess", "x")
	code(t, "confirm.missing", err)
	code(t, "confirm.missing", Ticket{}.Spend("x"))
}

func TestTicketIsBoundToItsContent(t *testing.T) {
	d := NewDesk()
	token, err := d.Issue("a", "x")
	require.NoError(t, err)
	ticket, err := d.Redeem(token, "x")
	require.NoError(t, err)
	code(t, "confirm.changed", ticket.Spend("y"))
}

func TestImpatientClicksGetOneTicket(t *testing.T) {
	d := NewDesk()
	token, err := d.Issue("a", "x")
	require.NoError(t, err)
	var won atomic.Int32
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			if _, err := d.Redeem(token, "x"); err == nil {
				won.Add(1)
			}
		})
	}
	wg.Wait()
	require.EqualValues(t, 1, won.Load())
}
