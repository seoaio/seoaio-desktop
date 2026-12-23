package update

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"slices"
	"strings"
)

// keys may sign releases, in base64. The private half stays on the computer that makes
// releases (deploy/desktop-sign-release.sh in the private repository of SEOAIO). To change
// the key, add the new one here in a release that the old one signs, and drop the old one
// in a later release.
var keys = []string{"kT4dDERpqTHi8A/y1NkzPWySlm/G/CtmUysDfxD7i5U="}

// Files of a release that the update reads besides the package.
const (
	sumsFile      = "SHA256SUMS.txt"
	signatureFile = sumsFile + ".sig"
)

// ErrBadSignature means that no key of the app signed these checksums for this version.
var ErrBadSignature = errors.New("the checksums are not signed for this version")

// Message is what a key signs for a release: the version and the checksums of its packages.
// With the version in it, the packages of one release cannot pass for another one.
func Message(version string, sums []byte) []byte {
	return append([]byte("SEOAIO Desktop "+strings.TrimPrefix(version, "v")+"\n"), sums...)
}

// Sign returns the signature file of a release.
func Sign(key ed25519.PrivateKey, version string, sums []byte) []byte {
	return []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(key, Message(version, sums))) + "\n")
}

// Verify checks a signature file with the keys of the app.
func Verify(version string, sums, signature []byte) error {
	list, err := appKeys()
	if err != nil {
		return err
	}
	return verify(list, version, sums, signature)
}

func verify(list []ed25519.PublicKey, version string, sums, signature []byte) error {
	sig, err := base64.StdEncoding.DecodeString(string(bytes.TrimSpace(signature)))
	if err != nil || len(sig) != ed25519.SignatureSize {
		return ErrBadSignature
	}
	message := Message(version, sums)
	if !slices.ContainsFunc(list, func(k ed25519.PublicKey) bool { return ed25519.Verify(k, message, sig) }) {
		return ErrBadSignature
	}
	return nil
}

func appKeys() ([]ed25519.PublicKey, error) {
	out := make([]ed25519.PublicKey, 0, len(keys))
	for _, k := range keys {
		raw, err := base64.StdEncoding.DecodeString(k)
		if err != nil || len(raw) != ed25519.PublicKeySize {
			return nil, errors.New("a key of the app is not an ed25519 public key")
		}
		out = append(out, raw)
	}
	return out, nil
}

// sumOf finds the checksum of one file in a SHA256SUMS file, as shasum and sha256sum write it.
func sumOf(sums []byte, name string) (string, bool) {
	for line := range strings.SplitSeq(string(sums), "\n") {
		hash, file, ok := strings.Cut(strings.TrimSpace(line), " ")
		file = strings.TrimPrefix(strings.TrimLeft(file, " "), "*")
		if ok && file == name && len(hash) == 64 && strings.Trim(strings.ToLower(hash), "0123456789abcdef") == "" {
			return strings.ToLower(hash), true
		}
	}
	return "", false
}
