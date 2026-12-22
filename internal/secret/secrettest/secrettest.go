// Package secrettest offers a keychain for tests, so that they never touch the real one.
package secrettest

import (
	"sync"

	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/secret"
)

// Vault keeps passwords in memory.
type Vault struct {
	// Broken makes every call fail, like a locked keychain.
	Broken bool

	mu     sync.Mutex
	values map[string]secret.Text
}

// Set stores a password.
func (v *Vault) Set(key string, value secret.Text) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.Broken {
		return fault.New("secret.unavailable")
	}
	if v.values == nil {
		v.values = map[string]secret.Text{}
	}
	v.values[key] = value
	return nil
}

// Get reads a password.
func (v *Vault) Get(key string) (secret.Text, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.Broken {
		return secret.Text{}, fault.New("secret.unavailable")
	}
	t, ok := v.values[key]
	if !ok {
		return secret.Text{}, fault.New("secret.missing")
	}
	return t, nil
}

// Delete removes a password.
func (v *Vault) Delete(key string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.Broken {
		return fault.New("secret.unavailable")
	}
	delete(v.values, key)
	return nil
}

// Len counts the stored passwords.
func (v *Vault) Len() int {
	v.mu.Lock()
	defer v.mu.Unlock()
	return len(v.values)
}
