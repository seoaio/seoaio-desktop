package update

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/guard"
)

const (
	// A package takes minutes on a slow line.
	downloadTimeout = 10 * time.Minute
	maxPackage      = 300 << 20
	maxUnpacked     = 600 << 20
	maxEntries      = 5000
	maxSums         = 64 << 10
	maxSignature    = 4 << 10
	// folder is the one folder in every package (scripts/pack.sh).
	folder = "SEOAIO Desktop"
	// AfterFlag hands the new copy of the app the process it waits for.
	AfterFlag = "--after-update="
	// Long enough for the old copy to close its window and database.
	settleLimit = 30 * time.Second
)

// programs names what each package holds for the system, inside its folder.
var programs = map[string]string{"darwin": "SEOAIO Desktop.app", "windows": "SEOAIO.exe", "linux": "SEOAIO"}

// Installer puts a newer release in the place of the running app.
type Installer struct {
	// Keys that may sign; nil means the keys of the app.
	Keys []ed25519.PublicKey
	// Program is the running program; empty means this one.
	Program string
	// System is the GOOS of the program; empty means this one.
	System string
	// LocalHosts lets downloads on this computer answer, in tests.
	LocalHosts []string
	// Vouch has the system check the new app before it takes the place of the old one; nil
	// means the check of the system: the Developer ID of SEOAIO and the notarization by Apple
	// on macOS, nothing elsewhere.
	Vouch func(ctx context.Context, app string) error
}

func (i Installer) system() string {
	if i.System != "" {
		return i.System
	}
	return runtime.GOOS
}

// Install downloads r, checks it and puts it in the place of the running app. It returns what
// to start: the app bundle on macOS, the program elsewhere. When it fails, the running app
// stays as it was.
func (i Installer) Install(ctx context.Context, r Release) (string, error) {
	system := i.system()
	inner, known := programs[system]
	if !r.Installable || !known || r.files.name == "" {
		return "", fault.New("update.no_package", r.Latest)
	}
	target, err := i.target(system)
	if err != nil {
		return "", err
	}
	stage := staging(target)
	if err := os.RemoveAll(stage); err != nil {
		return "", fault.New("update.cannot_write", filepath.Dir(target)).WithCause(err)
	}
	if err := os.Mkdir(stage, 0o700); err != nil {
		return "", fault.New("update.cannot_write", filepath.Dir(target)).WithCause(err)
	}
	defer func() { _ = os.RemoveAll(stage) }()

	client := guard.NewClient(guard.Options{Timeout: downloadTimeout, LocalHosts: i.LocalHosts})
	defer client.CloseIdleConnections()
	sums, err := fetch(ctx, client, r.files.sums, maxSums)
	if err != nil {
		return "", err
	}
	signature, err := fetch(ctx, client, r.files.signature, maxSignature)
	if err != nil {
		return "", err
	}
	if err := i.verify(r.Latest, sums, signature); err != nil {
		return "", fault.New("update.bad_signature", r.Latest).WithCause(err)
	}
	want, ok := sumOf(sums, r.files.name)
	if !ok {
		return "", fault.New("update.bad_package", r.Latest).WithCause(errors.New("no checksum of " + r.files.name))
	}
	pack := filepath.Join(stage, r.files.name)
	if err := download(ctx, client, r.files.pack, pack, want, r.Latest); err != nil {
		return "", err
	}
	fresh := filepath.Join(stage, "new")
	if err := unpack(pack, fresh, folder+"/"+inner); err != nil {
		return "", fault.New("update.bad_package", r.Latest).WithCause(err)
	}
	if err := complete(fresh, system); err != nil {
		return "", fault.New("update.bad_package", r.Latest).WithCause(err)
	}
	if err := i.vouch(ctx, fresh); err != nil {
		return "", fault.New("update.not_ours", r.Latest).WithCause(err)
	}
	if err := swap(target, fresh, filepath.Join(stage, "old"), system); err != nil {
		return "", fault.New("update.cannot_write", filepath.Dir(target)).WithCause(err)
	}
	return target, nil
}

func (i Installer) verify(version string, sums, signature []byte) error {
	if i.Keys != nil {
		return verify(i.Keys, version, sums, signature)
	}
	return Verify(version, sums, signature)
}

func (i Installer) vouch(ctx context.Context, app string) error {
	if i.Vouch != nil {
		return i.Vouch(ctx, app)
	}
	if i.system() == "darwin" {
		return vouchMac(ctx, app)
	}
	return nil
}

// target is what Install replaces: the app bundle on macOS, the program elsewhere.
func (i Installer) target(system string) (string, error) {
	program, err := running(i.Program)
	if err != nil {
		return "", fault.New("update.not_found").WithCause(err)
	}
	if system != "darwin" {
		return program, nil
	}
	// …/SEOAIO Desktop.app/Contents/MacOS/SEOAIO
	macos := filepath.Dir(program)
	contents := filepath.Dir(macos)
	bundle := filepath.Dir(contents)
	if filepath.Base(macos) != "MacOS" || filepath.Base(contents) != "Contents" || filepath.Ext(bundle) != ".app" {
		return "", fault.New("update.not_found").WithCause(errors.New("not inside an app bundle"))
	}
	// macOS runs an app it quarantined from a copy that cannot be changed, until the person
	// moves it, for example into Applications.
	if strings.Contains(bundle, "/AppTranslocation/") {
		return "", fault.New("update.move_first")
	}
	return bundle, nil
}

func running(program string) (string, error) {
	if program == "" {
		p, err := os.Executable()
		if err != nil {
			return "", fmt.Errorf("find the program: %w", err)
		}
		program = p
	}
	p, err := filepath.EvalSymlinks(program)
	if err != nil {
		return "", fmt.Errorf("find the program: %w", err)
	}
	return filepath.Abs(p)
}

// staging is the folder next to target where Install works, on the same disk, so that the new
// app moves into place in one step.
func staging(target string) string {
	return filepath.Join(filepath.Dir(target), "."+filepath.Base(target)+".update")
}

func fetch(ctx context.Context, client *http.Client, address string, limit int64) ([]byte, error) {
	resp, err := get(ctx, client, address)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := guard.ReadLimited(resp.Body, limit)
	if err != nil {
		return nil, fault.New("update.unreachable").WithCause(err)
	}
	return body, nil
}

// download writes the package of version to path and checks its SHA-256 against want.
func download(ctx context.Context, client *http.Client, address, path, want, version string) error {
	resp, err := get(ctx, client, address)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.ContentLength > maxPackage {
		return fault.New("update.too_large")
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // G304: in the working folder of Install.
	if err != nil {
		return fault.New("update.cannot_write", filepath.Dir(path)).WithCause(err)
	}
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, hash), io.LimitReader(resp.Body, maxPackage+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	switch {
	case err != nil:
		return fault.New("update.unreachable").WithCause(err)
	case n > maxPackage:
		return fault.New("update.too_large")
	case hex.EncodeToString(hash.Sum(nil)) != want:
		return fault.New("update.bad_package", version).WithCause(errors.New("checksum differs"))
	}
	return nil
}

func get(ctx context.Context, client *http.Client, address string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, fault.New("update.unreachable").WithCause(err)
	}
	resp, err := client.Do(req)
	if err != nil {
		if errors.Is(err, guard.ErrPrivate) {
			return nil, fault.New("address.private").WithCause(err)
		}
		return nil, fault.New("update.unreachable").WithCause(err)
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, fault.New("update.refused", strconv.Itoa(resp.StatusCode))
	}
	return resp, nil
}

// unpack writes what lies at inner in the package, a folder or one file, to out. It takes only
// plain files and folders, each inside out, and stops at a package that would unpack to more
// than the limits.
func unpack(pack, out, inner string) error {
	if strings.HasSuffix(pack, ".tar.gz") {
		return untar(pack, out, inner)
	}
	z, err := zip.OpenReader(pack)
	if err != nil {
		return fmt.Errorf("open package: %w", err)
	}
	defer func() { _ = z.Close() }()
	w := writer{out: out}
	for _, f := range z.File {
		rel, ok := within(f.Name, inner)
		if !ok {
			continue
		}
		if err := w.entry(rel, f.Mode(), int64(f.UncompressedSize64), f.Open); err != nil { //nolint:gosec // G115: the size is checked against the limit.
			return err
		}
	}
	return w.found()
}

func untar(pack, out, inner string) error {
	f, err := os.Open(pack) //nolint:gosec // G304: the package Install downloaded.
	if err != nil {
		return fmt.Errorf("open package: %w", err)
	}
	defer func() { _ = f.Close() }()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("open package: %w", err)
	}
	defer func() { _ = gz.Close() }()
	r := tar.NewReader(gz)
	w := writer{out: out}
	for {
		h, err := r.Next()
		if errors.Is(err, io.EOF) {
			return w.found()
		}
		if err != nil {
			return fmt.Errorf("read package: %w", err)
		}
		rel, ok := within(h.Name, inner)
		if !ok {
			continue
		}
		if h.Typeflag != tar.TypeReg && h.Typeflag != tar.TypeDir {
			return fmt.Errorf("the package holds something that is no file: %q", h.Name)
		}
		open := func() (io.ReadCloser, error) { return io.NopCloser(r), nil }
		if err := w.entry(rel, h.FileInfo().Mode(), h.Size, open); err != nil {
			return err
		}
	}
}

// within returns the path of name below inner, "" for inner itself.
func within(name, inner string) (string, bool) {
	name = strings.TrimSuffix(name, "/")
	if name == inner {
		return "", true
	}
	rel, ok := strings.CutPrefix(name, inner+"/")
	return rel, ok
}

// writer puts the entries of a package below out.
type writer struct {
	out     string
	entries int
	total   int64
	any     bool
}

func (w *writer) entry(rel string, mode fs.FileMode, size int64, open func() (io.ReadCloser, error)) error {
	w.entries++
	w.total += max(size, 0)
	switch {
	case w.entries > maxEntries || size > maxUnpacked || w.total > maxUnpacked:
		return errors.New("the package unpacks to too much")
	case rel != "" && (strings.Contains(rel, `\`) || !filepath.IsLocal(filepath.FromSlash(rel))):
		return fmt.Errorf("the package names a path outside its folder: %q", rel)
	case !mode.IsDir() && !mode.IsRegular():
		return fmt.Errorf("the package holds something that is no file: %q", rel)
	}
	path := filepath.Join(w.out, filepath.FromSlash(rel))
	if mode.IsDir() {
		if err := os.MkdirAll(path, 0o755); err != nil { //nolint:gosec // G301: an installed app is readable by everyone.
			return fmt.Errorf("unpack: %w", err)
		}
		return nil
	}
	w.any = true
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { //nolint:gosec // G301: an installed app is readable by everyone.
		return fmt.Errorf("unpack: %w", err)
	}
	perm := fs.FileMode(0o644)
	if mode&0o111 != 0 {
		perm = 0o755
	}
	src, err := open()
	if err != nil {
		return fmt.Errorf("unpack: %w", err)
	}
	defer func() { _ = src.Close() }()
	// O_EXCL: a name that comes twice is refused.
	dst, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm) //nolint:gosec // G304: a local path below out, checked above.
	if err != nil {
		return fmt.Errorf("unpack: %w", err)
	}
	n, err := io.Copy(dst, io.LimitReader(src, size+1))
	if cerr := dst.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("unpack: %w", err)
	}
	if n != size {
		return fmt.Errorf("the package is cut short at %q", rel)
	}
	return nil
}

func (w *writer) found() error {
	if !w.any {
		return errors.New("the package holds no app for this system")
	}
	return nil
}

// complete checks that the new app has its program.
func complete(fresh, system string) error {
	program := fresh
	if system == "darwin" {
		program = filepath.Join(fresh, "Contents", "MacOS", "SEOAIO")
		if _, err := os.Stat(filepath.Join(fresh, "Contents", "Info.plist")); err != nil {
			return fmt.Errorf("the app has no Info.plist: %w", err)
		}
	}
	info, err := os.Stat(program)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return errors.New("the package holds no program")
	}
	return nil
}

// swap puts fresh where target is. On macOS the old bundle goes to old first, and comes back
// when the new one cannot move in. Windows keeps a running program in place, so it is renamed
// to target.old, which the new copy removes when it starts. Elsewhere a rename replaces the
// program in one step; the running one goes on from the file it opened.
func swap(target, fresh, old, system string) error {
	switch system {
	case "darwin":
		if err := os.Rename(target, old); err != nil {
			return fmt.Errorf("move the old app: %w", err)
		}
		if err := os.Rename(fresh, target); err != nil {
			if back := os.Rename(old, target); back != nil {
				return errors.Join(fmt.Errorf("move the new app: %w", err), fmt.Errorf("put the old app back: %w", back))
			}
			return fmt.Errorf("move the new app: %w", err)
		}
	case "windows":
		aside := target + ".old"
		if err := os.Remove(aside); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("remove %s: %w", aside, err)
		}
		if err := os.Rename(target, aside); err != nil {
			return fmt.Errorf("move the old program: %w", err)
		}
		if err := os.Rename(fresh, target); err != nil {
			if back := os.Rename(aside, target); back != nil {
				return errors.Join(fmt.Errorf("move the new program: %w", err), fmt.Errorf("put the old program back: %w", back))
			}
			return fmt.Errorf("move the new program: %w", err)
		}
	default:
		if err := os.Rename(fresh, target); err != nil {
			return fmt.Errorf("move the new program: %w", err)
		}
	}
	return nil
}

// Settle runs before the window opens. A copy that an update started waits until the old copy
// has ended, for they may not run at the same time, and what an update left behind is removed.
func Settle(args []string) {
	for _, a := range args {
		if pid, err := strconv.Atoi(strings.TrimPrefix(a, AfterFlag)); strings.HasPrefix(a, AfterFlag) && err == nil && pid > 0 && pid != os.Getpid() {
			awaitExit(pid, settleLimit)
		}
	}
	program, err := running("")
	if err != nil {
		return
	}
	CleanUp(program, runtime.GOOS)
}

// CleanUp removes what an update of program left: its working folder and, on Windows, the old
// program.
func CleanUp(program, system string) {
	target := program
	if system == "darwin" {
		target = filepath.Dir(filepath.Dir(filepath.Dir(program)))
		if filepath.Ext(target) != ".app" {
			return
		}
	}
	_ = os.RemoveAll(staging(target))
	if system == "windows" {
		_ = os.Remove(target + ".old")
	}
}
