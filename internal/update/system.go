package update

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

const (
	// BundleID names the app on macOS (build/darwin/Info.plist).
	BundleID = "vn.seoaio.desktop"
	// Team is the Apple team whose Developer ID signs the app for macOS.
	Team = "VMWF872JPJ"
)

// requirement is what codesign demands of the new app: this app, signed with a Developer ID
// of the team (the two fields mark a Developer ID certificate and its issuer at Apple).
const requirement = `=identifier "` + BundleID + `" and anchor apple generic` +
	` and certificate 1[field.1.2.840.113635.100.6.2.6] and certificate leaf[field.1.2.840.113635.100.6.1.13]` +
	` and certificate leaf[subject.OU] = "` + Team + `"`

// vouchMac has macOS check the new app: the signature of every file with the Developer ID of
// the team, then Gatekeeper, which also wants it notarized by Apple. A file that the app
// downloads itself is not marked as downloaded, so macOS would not check it when it opens.
func vouchMac(ctx context.Context, app string) error {
	if err := tool(ctx, "/usr/bin/codesign", "--verify", "--deep", "--strict", "-R", requirement, app); err != nil {
		return fmt.Errorf("codesign: %w", err)
	}
	if err := tool(ctx, "/usr/sbin/spctl", "--assess", "--type", "execute", app); err != nil {
		return fmt.Errorf("gatekeeper: %w", err)
	}
	return nil
}

func tool(ctx context.Context, name string, args ...string) error {
	var out bytes.Buffer
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // G204: fixed programs of macOS, given the new app.
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(out.String()))
	}
	return nil
}

// Restart starts the app that Install put in place. The new copy waits until this one has
// ended (Settle), so this one quits next.
func (i Installer) Restart(start string) error {
	after := AfterFlag + strconv.Itoa(os.Getpid())
	if i.system() == "darwin" {
		// open returns once the app runs; -n starts a new copy beside this one.
		if err := tool(context.Background(), "/usr/bin/open", "-n", start, "--args", after); err != nil {
			return fmt.Errorf("open the new app: %w", err)
		}
		return nil
	}
	// The new program outlives this one, so no context ends it.
	cmd := exec.CommandContext(context.Background(), start, after) //nolint:gosec // G204: the program Install put in place.
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start the new program: %w", err)
	}
	if err := cmd.Process.Release(); err != nil {
		return errors.Join(errors.New("release the new program"), err)
	}
	return nil
}
