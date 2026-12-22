//go:build !bindings

package main

import "seoaio/desktop/internal/store"

func dataDir() (string, error) { return store.DefaultDir() }
