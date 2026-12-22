// Package confirm makes sure that nothing leaves the computer before a person has seen it.
//
// A review produces a token for exactly one content and one destination. The token buys one
// Ticket, and the sender refuses to work without a Ticket for what it is about to send. A
// Ticket cannot be made outside this package.
package confirm

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"seoaio/desktop/internal/fault"
)

// Life of a token. Longer than reading a post takes, shorter than a lunch break.
const Life = 15 * time.Minute

type entry struct {
	subject string
	digest  string
	expires time.Time
}

// Desk hands out tokens and takes them back. Tokens live in memory only, so closing the app
// voids them all.
type Desk struct {
	Now func() time.Time

	mu      sync.Mutex
	entries map[string]entry
}

// NewDesk returns a desk without tokens.
func NewDesk() *Desk { return &Desk{Now: time.Now, entries: map[string]entry{}} }

// Ticket is the permission to send one thing once.
type Ticket struct {
	digest string
	used   *sync.Once
}

// Digest identifies content and destination together.
func Digest(content any) (string, error) {
	raw, err := json.Marshal(content)
	if err != nil {
		return "", fmt.Errorf("digest: %w", err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

// Issue returns a token for reviewed content. An older token for the same subject is void.
func (d *Desk) Issue(subject string, content any) (string, error) {
	digest, err := Digest(content)
	if err != nil {
		return "", err
	}
	token := rand.Text()
	d.mu.Lock()
	defer d.mu.Unlock()
	now := d.Now()
	for t, e := range d.entries {
		if e.subject == subject || now.After(e.expires) {
			delete(d.entries, t)
		}
	}
	d.entries[token] = entry{subject: subject, digest: digest, expires: now.Add(Life)}
	return token, nil
}

// Redeem swaps a token for a Ticket if the content is still what was reviewed. The token is
// spent in every case: whoever wants to try again has to look again.
func (d *Desk) Redeem(token string, content any) (Ticket, error) {
	digest, err := Digest(content)
	if err != nil {
		return Ticket{}, err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	e, ok := d.entries[token]
	delete(d.entries, token)
	switch {
	case !ok:
		return Ticket{}, fault.New("confirm.missing")
	case d.Now().After(e.expires):
		return Ticket{}, fault.New("confirm.expired")
	case e.digest != digest:
		return Ticket{}, fault.New("confirm.changed")
	}
	return Ticket{digest: digest, used: new(sync.Once)}, nil
}

// Spend reports an error unless the ticket was given for this content and is still unused.
func (t Ticket) Spend(content any) error {
	if t.used == nil {
		return fault.New("confirm.missing")
	}
	digest, err := Digest(content)
	if err != nil {
		return err
	}
	if digest != t.digest {
		return fault.New("confirm.changed")
	}
	err = fault.New("confirm.missing")
	t.used.Do(func() { err = nil })
	return err
}
