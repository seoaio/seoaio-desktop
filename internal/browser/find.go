// Package browser drives a window of Chrome, Edge, Brave or Chromium that SEOAIO opens with a
// profile of its own, to fill in the forms of the places where links are placed by hand. The
// person sees the window and finishes every form there; the profile keeps the sessions at
// those places, apart from the person's normal browser.
//
// The browser is reached through its DevTools, only on this computer. It stays open when the
// app closes, and the next start of the app finds it again.
package browser

import (
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"

	"seoaio/desktop/internal/fault"
)

// Program is a browser installed on this computer.
type Program struct {
	Name string `json:"name"`
	Path string `json:"-"`
}

type candidate struct{ name, path string }

// Find returns the first installed browser of the list: Chrome, Edge, Brave, Chromium.
func Find() (Program, error) {
	return find(goruntime.GOOS, os.Getenv, exists, exec.LookPath)
}

func exists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func find(system string, env func(string) string, exists func(string) bool, look func(string) (string, error)) (Program, error) {
	var list []candidate
	switch system {
	case "darwin":
		for _, root := range []string{"/Applications", filepath.Join(env("HOME"), "Applications")} {
			for _, app := range []candidate{{"Google Chrome", "Google Chrome"}, {"Microsoft Edge", "Microsoft Edge"}, {"Brave", "Brave Browser"}, {"Chromium", "Chromium"}} {
				list = append(list, candidate{app.name, filepath.Join(root, app.path+".app", "Contents", "MacOS", app.path)})
			}
		}
	case "windows":
		for _, root := range []string{env("ProgramFiles"), env("ProgramFiles(x86)"), env("LocalAppData")} {
			if root == "" {
				continue
			}
			for _, app := range []candidate{
				{"Google Chrome", `Google\Chrome\Application\chrome.exe`}, {"Microsoft Edge", `Microsoft\Edge\Application\msedge.exe`},
				{"Brave", `BraveSoftware\Brave-Browser\Application\brave.exe`}, {"Chromium", `Chromium\Application\chrome.exe`},
			} {
				list = append(list, candidate{app.name, root + `\` + app.path})
			}
		}
	default:
		for _, app := range []candidate{
			{"Google Chrome", "google-chrome"}, {"Google Chrome", "google-chrome-stable"}, {"Chromium", "chromium"}, {"Chromium", "chromium-browser"},
			{"Microsoft Edge", "microsoft-edge"}, {"Microsoft Edge", "microsoft-edge-stable"}, {"Brave", "brave-browser"},
		} {
			if path, err := look(app.path); err == nil {
				list = append(list, candidate{app.name, path})
			}
		}
	}
	for _, c := range list {
		if exists(c.path) {
			return Program{Name: c.name, Path: c.path}, nil
		}
	}
	return Program{}, fault.New("browser.none")
}
