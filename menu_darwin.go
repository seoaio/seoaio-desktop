package main

import "github.com/wailsapp/wails/v2/pkg/menu"

// On macOS the shortcuts for copy, paste and undo work only with an edit menu.
func appMenu() *menu.Menu {
	return menu.NewMenuFromItems(menu.AppMenu(), menu.EditMenu(), menu.WindowMenu())
}
