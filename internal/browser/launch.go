package browser

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"seoaio/desktop/internal/fault"
)

// listening is how the browser names its DevTools when it starts.
const listening = "DevTools listening on "

// launch starts the browser with the profile in dir and returns the address of its DevTools.
// The browser outlives the call and the app: closing it is the person's choice.
func launch(ctx context.Context, p Program, dir string, extra []string) (string, <-chan struct{}, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", nil, fmt.Errorf("create browser profile: %w", err)
	}
	args := append([]string{
		"--user-data-dir=" + dir,
		// Port 0: the browser takes a free one and tells it. DevTools answer only on 127.0.0.1.
		"--remote-debugging-port=0",
		"--no-first-run",
		"--no-default-browser-check",
	}, extra...)
	args = append(args, "about:blank")
	// Not ended with the call: the window stays for the person.
	cmd := exec.CommandContext(context.WithoutCancel(ctx), p.Path, args...) //nolint:gosec // G204: a browser found in its usual place, with fixed flags.
	errs, err := cmd.StderrPipe()
	if err != nil {
		return "", nil, fmt.Errorf("start browser: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return "", nil, fault.New("browser.no_start", p.Name).WithCause(err)
	}
	found := make(chan string, 1)
	exited := make(chan struct{})
	go func() {
		lines := bufio.NewScanner(errs)
		told := false
		for lines.Scan() {
			if line := lines.Text(); !told && strings.HasPrefix(line, listening) {
				found <- strings.TrimSpace(strings.TrimPrefix(line, listening))
				told = true
			}
		}
		// The browser keeps writing there; reading on keeps it from waiting for a reader.
		_, _ = io.Copy(io.Discard, errs)
		if !told {
			found <- "" // it ended without DevTools: another window of the same profile took over
		}
		_ = cmd.Wait()
		close(exited)
	}()
	select {
	case address := <-found:
		if address == "" {
			address, err = activePort(dir)
		}
		return address, exited, err
	case <-ctx.Done():
		return "", nil, fault.New("browser.no_start", p.Name).WithCause(ctx.Err())
	}
}

// activePort reads the address that a running browser of the profile wrote down.
func activePort(dir string) (string, error) {
	data, err := os.ReadFile(filepath.Join(dir, "DevToolsActivePort")) //nolint:gosec // G304: a file of the browser profile of the app.
	if err != nil {
		return "", err
	}
	lines := strings.Fields(string(data))
	if len(lines) < 2 || !strings.HasPrefix(lines[1], "/devtools/browser/") {
		return "", errors.New("DevToolsActivePort without an address")
	}
	return "ws://127.0.0.1:" + lines[0] + lines[1], nil
}
