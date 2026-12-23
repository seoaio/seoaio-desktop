// Signsums makes the key that signs releases of SEOAIO Desktop, signs the checksums of a
// release with it, and checks a signature with the keys built into the app.
//
//	go run ./scripts/signsums new <key file>                       a new key; prints its public half
//	go run ./scripts/signsums sign <key file> <version> <SHA256SUMS.txt>  writes SHA256SUMS.txt.sig
//	go run ./scripts/signsums check <version> <SHA256SUMS.txt>      as the app checks it
//
// The key file holds the private key: keep it outside the repository, readable only by you.
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"os"

	"seoaio/desktop/internal/update"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "signsums:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	switch {
	case len(args) == 2 && args[0] == "new":
		return create(args[1])
	case len(args) == 4 && args[0] == "sign":
		return sign(args[1], args[2], args[3])
	case len(args) == 3 && args[0] == "check":
		return check(args[1], args[2])
	}
	return errors.New("usage: signsums new <key file> | sign <key file> <version> <SHA256SUMS.txt> | check <version> <SHA256SUMS.txt>")
}

func create(path string) error {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return fmt.Errorf("make key: %w", err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(private)
	if err != nil {
		return fmt.Errorf("encode key: %w", err)
	}
	// O_EXCL: an existing key is never replaced.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // G304: the key file the person names.
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	if err := pem.Encode(f, &pem.Block{Type: "PRIVATE KEY", Bytes: der}); err != nil {
		_ = f.Close()
		return fmt.Errorf("write key: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("write key: %w", err)
	}
	fmt.Println(base64.StdEncoding.EncodeToString(public))
	return nil
}

func sign(keyFile, version, sumsFile string) error {
	raw, err := os.ReadFile(keyFile) //nolint:gosec // G304: the key file the person names.
	if err != nil {
		return fmt.Errorf("read key: %w", err)
	}
	block, _ := pem.Decode(raw)
	if block == nil || block.Type != "PRIVATE KEY" {
		return errors.New("the key file holds no private key")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return fmt.Errorf("read key: %w", err)
	}
	key, ok := parsed.(ed25519.PrivateKey)
	if !ok {
		return errors.New("the key is not an ed25519 key")
	}
	sums, err := os.ReadFile(sumsFile) //nolint:gosec // G304: the checksums the person names.
	if err != nil {
		return fmt.Errorf("read checksums: %w", err)
	}
	if err := os.WriteFile(sumsFile+".sig", update.Sign(key, version, sums), 0o644); err != nil { //nolint:gosec // G306: the signature is public.
		return fmt.Errorf("write signature: %w", err)
	}
	return nil
}

func check(version, sumsFile string) error {
	sums, err := os.ReadFile(sumsFile) //nolint:gosec // G304: the checksums the person names.
	if err != nil {
		return fmt.Errorf("read checksums: %w", err)
	}
	signature, err := os.ReadFile(sumsFile + ".sig") //nolint:gosec // G304: next to them.
	if err != nil {
		return fmt.Errorf("read signature: %w", err)
	}
	if err := update.Verify(version, sums, signature); err != nil {
		return err
	}
	fmt.Println("signed by a key of the app for", version)
	return nil
}
