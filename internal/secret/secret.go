// Package secret keeps passwords in the keychain of the operating system.
package secret

import (
	"errors"
	"log/slog"

	"github.com/zalando/go-keyring"

	"seoaio/desktop/internal/fault"
)

// Service is the name under which the entries appear in the keychain.
const Service = "SEOAIO Desktop"

const hidden = "[hidden]"

// Text is a password. Printing, logging and encoding it only ever shows a placeholder.
type Text struct{ value string }

// NewText wraps a password.
func NewText(value string) Text { return Text{value: value} }

// Reveal returns the password itself.
func (t Text) Reveal() string { return t.value }

func (Text) String() string { return hidden }

// GoString covers %#v.
func (Text) GoString() string { return hidden }

// LogValue covers slog.
func (Text) LogValue() slog.Value { return slog.StringValue(hidden) }

// MarshalJSON covers exports and the interface.
func (Text) MarshalJSON() ([]byte, error) { return []byte(`"` + hidden + `"`), nil }

// Vault stores passwords by key.
type Vault interface {
	Set(key string, value Text) error
	Get(key string) (Text, error)
	Delete(key string) error
}

// Keychain is the Vault of the operating system: Keychain on macOS, Credential Manager on
// Windows, Secret Service on Linux. There is no fallback to a file on purpose.
type Keychain struct{}

// Set stores or replaces a password.
func (Keychain) Set(key string, value Text) error {
	if err := keyring.Set(Service, key, value.value); err != nil {
		return fault.New("secret.unavailable").WithCause(err)
	}
	return nil
}

// Get reads a password.
func (Keychain) Get(key string) (Text, error) {
	v, err := keyring.Get(Service, key)
	if errors.Is(err, keyring.ErrNotFound) {
		return Text{}, fault.New("secret.missing").WithCause(err)
	}
	if err != nil {
		return Text{}, fault.New("secret.unavailable").WithCause(err)
	}
	return Text{value: v}, nil
}

// Delete removes a password. A password that is already gone is fine.
func (Keychain) Delete(key string) error {
	if err := keyring.Delete(Service, key); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return fault.New("secret.unavailable").WithCause(err)
	}
	return nil
}
