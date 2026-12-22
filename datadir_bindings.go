//go:build bindings

package main

import (
	"os"
	"path/filepath"
)

// dataDir keeps the build away from the person's data: Wails starts the program once, with
// this tag, to read which methods the interface may call.
func dataDir() (string, error) {
	return filepath.Join(os.TempDir(), "seoaio-bindings"), nil
}
