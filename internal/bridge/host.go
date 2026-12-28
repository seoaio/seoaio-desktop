// Package bridge offers the usecases to the interface. It holds no rules of its own.
//
// The interface calls every exported method of Websites, Posts, Directories, Links,
// SEOAIO, Publish, Assistants and App. bridge_test.go keeps the list of them, so that a new
// method that could send something does not appear unnoticed.
package bridge

import (
	"context"
	"net/url"
	"os/exec"
	goruntime "runtime"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v2/pkg/logger"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/guard"
	"seoaio/desktop/internal/secret"
)

// File is a kind of file in a file dialog, for example "CSV" and "*.csv".
type File struct{ Name, Pattern string }

// Host is the window around the interface.
type Host interface {
	// Context lives as long as the window.
	Context() context.Context
	Browse(address string)
	PickFile(title string, kind File) (string, error)
	SaveFile(title, name string, kind File) (string, error)
	Emit(event string, data any)
	OpenFolder(dir string) error
	// Copy puts a password on the clipboard.
	Copy(text secret.Text) error
	// Quit closes the window and ends the app.
	Quit()
}

// Window is the Host of the real app.
type Window struct {
	mu   sync.Mutex
	ctx  context.Context
	stop context.CancelFunc
}

// Start is called when the window opens.
func (w *Window) Start(ctx context.Context) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.ctx, w.stop = context.WithCancel(ctx)
}

// Stop ends everything that is still running.
func (w *Window) Stop(context.Context) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.stop != nil {
		w.stop()
	}
}

// Context lives as long as the window.
func (w *Window) Context() context.Context {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.ctx
}

// Browse opens an address in the person's normal browser.
func (w *Window) Browse(address string) { runtime.BrowserOpenURL(w.Context(), address) }

// PickFile asks for a file to read. It returns "" when the person changes their mind.
func (w *Window) PickFile(title string, kind File) (string, error) {
	return runtime.OpenFileDialog(w.Context(), runtime.OpenDialogOptions{Title: title, Filters: []runtime.FileFilter{{DisplayName: kind.Name, Pattern: kind.Pattern}}})
}

// SaveFile asks where to write a file. It returns "" when the person changes their mind.
func (w *Window) SaveFile(title, name string, kind File) (string, error) {
	return runtime.SaveFileDialog(w.Context(), runtime.SaveDialogOptions{Title: title, DefaultFilename: name, Filters: []runtime.FileFilter{{DisplayName: kind.Name, Pattern: kind.Pattern}}})
}

// Emit tells the interface that something happened.
func (w *Window) Emit(event string, data any) { runtime.EventsEmit(w.Context(), event, data) }

// Quit closes the window and ends the app.
func (w *Window) Quit() { runtime.Quit(w.Context()) }

// Copy puts a password on the clipboard.
func (w *Window) Copy(text secret.Text) error {
	if err := runtime.ClipboardSetText(w.Context(), text.Reveal()); err != nil {
		return fault.New("app.no_clipboard").WithCause(err)
	}
	return nil
}

// OpenFolder shows a folder in the file manager.
func (w *Window) OpenFolder(dir string) error {
	name := map[string]string{"darwin": "open", "windows": "explorer"}[goruntime.GOOS]
	if name == "" {
		name = "xdg-open"
	}
	// Ends with the window at the latest.
	cmd := exec.CommandContext(w.Context(), name, dir) //nolint:gosec // G204: one of three fixed programs, given a folder, not a command line.
	if err := cmd.Start(); err != nil {
		return fault.New("app.no_folder").WithCause(err)
	}
	go func() { _ = cmd.Wait() }() // explorer reports failure even when it worked
	return nil
}

// Characters that Wails refuses to hand to the system, in the form that means the same.
var browserSafe = strings.NewReplacer(
	";", "%3B", "|", "%7C", "`", "%60", "$", "%24", `\`, "%5C", "<", "%3C", ">", "%3E", "*", "%2A",
	"{", "%7B", "}", "%7D", "[", "%5B", "]", "%5D", "(", "%28", ")", "%29", "~", "%7E", "!", "%21", " ", "%20",
)

// openAddress opens a web address in the person's browser and refuses everything else.
func openAddress(h Host, raw string) error {
	u, err := guard.ParseURL(raw)
	if err != nil {
		return fault.New("address.invalid").WithCause(err)
	}
	u.RawQuery = asciiQuery(u.RawQuery)
	h.Browse(browserSafe.Replace(u.String()))
	return nil
}

func asciiQuery(q string) string {
	var b strings.Builder
	for _, r := range q {
		if r < 0x80 {
			b.WriteRune(r)
		} else {
			b.WriteString(url.QueryEscape(string(r)))
		}
	}
	return b.String()
}

// Quiet is the logger for Wails. When a call fails, Wails logs the whole message, and that
// may hold an application password. So only the fact is logged.
type Quiet struct{ Out logger.Logger }

// Print drops the text.
func (Quiet) Print(string) {}

// Trace drops the text.
func (Quiet) Trace(string) {}

// Debug drops the text.
func (Quiet) Debug(string) {}

// Info drops the text.
func (Quiet) Info(string) {}

// Warning notes that there was one.
func (q Quiet) Warning(string) { q.Out.Warning("warning from the window layer (details left out)") }

// Error notes that there was one.
func (q Quiet) Error(string) { q.Out.Error("error in the window layer (details left out)") }

// Fatal notes that there was one and ends the app.
func (q Quiet) Fatal(string) { q.Out.Fatal("fatal error in the window layer (details left out)") }
