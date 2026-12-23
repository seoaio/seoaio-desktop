// SEOAIO Desktop helps website owners to place links by hand. See README.md.
package main

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"os"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/logger"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"

	"seoaio/desktop/internal/bridge"
	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/secret"
	"seoaio/desktop/internal/store"
	"seoaio/desktop/internal/update"
)

// A placeholder is committed in dist, so that tests run before the interface was built.
//
//go:embed all:frontend/dist
var assets embed.FS

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "seoaio:", err)
		os.Exit(1)
	}
}

func run() (err error) {
	// After an update, the old copy may still be closing.
	update.Settle(os.Args[1:])
	ui, err := fs.Sub(assets, "frontend/dist")
	if err != nil {
		return fmt.Errorf("open interface: %w", err)
	}
	dir, err := dataDir()
	if err != nil {
		return err
	}
	db, err := store.Open(context.Background(), dir)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := db.Close(); err == nil {
			err = cerr
		}
	}()
	window := &bridge.Window{}
	return wails.Run(&options.App{
		Title:            "SEOAIO Desktop",
		Width:            1240,
		Height:           820,
		MinWidth:         900,
		MinHeight:        600,
		AssetServer:      &assetserver.Options{Assets: ui},
		Menu:             appMenu(),
		BackgroundColour: options.NewRGB(255, 255, 255),
		OnStartup:        window.Start,
		OnShutdown:       window.Stop,
		Bind:             bridge.New(db, dir, secret.Keychain{}, window).All(),
		ErrorFormatter:   func(err error) any { return fault.Format(err) },
		Logger:           bridge.Quiet{Out: logger.NewDefaultLogger()},
		LogLevel:         logger.ERROR,
		// Without this the Tab key skips every button on macOS.
		Mac: &mac.Options{Preferences: &mac.Preferences{TabFocusesLinks: mac.Enabled}},
		// Two copies of the app would change the same data without knowing of each other.
		SingleInstanceLock: &options.SingleInstanceLock{UniqueId: "vn.seoaio.desktop"},
	})
}
