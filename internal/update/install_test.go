package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/guard"
)

const tag = "v1.2.0"

// entry of a package: a file, a folder (name ends in /) or a link.
type entry struct {
	name, body string
	mode       fs.FileMode
}

func zipOf(t *testing.T, entries []entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, e := range entries {
		h := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		h.SetMode(e.mode)
		w, err := z.CreateHeader(h)
		require.NoError(t, err)
		_, err = w.Write([]byte(e.body))
		require.NoError(t, err)
	}
	require.NoError(t, z.Close())
	return buf.Bytes()
}

func tarOf(t *testing.T, entries []entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	w := tar.NewWriter(gz)
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Mode: int64(e.mode.Perm()), Size: int64(len(e.body)), Typeflag: tar.TypeReg}
		switch {
		case e.mode.IsDir():
			h.Typeflag, h.Size = tar.TypeDir, 0
		case e.mode&fs.ModeSymlink != 0:
			h.Typeflag, h.Linkname, h.Size = tar.TypeSymlink, e.body, 0
		}
		require.NoError(t, w.WriteHeader(h))
		if h.Typeflag == tar.TypeReg {
			_, err := w.Write([]byte(e.body))
			require.NoError(t, err)
		}
	}
	require.NoError(t, w.Close())
	require.NoError(t, gz.Close())
	return buf.Bytes()
}

// shipped is a package as scripts/pack.sh makes it, with the program saying what.
func shipped(t *testing.T, system, what string) []byte {
	t.Helper()
	notices := []entry{{"SEOAIO Desktop/", "", fs.ModeDir | 0o755}, {"SEOAIO Desktop/LICENSE", "Apache", 0o644}}
	switch system {
	case "darwin":
		app := "SEOAIO Desktop/SEOAIO Desktop.app/"
		return zipOf(t, append(notices,
			entry{app, "", fs.ModeDir | 0o755}, entry{app + "Contents/", "", fs.ModeDir | 0o755},
			entry{app + "Contents/Info.plist", "<plist/>", 0o644},
			entry{app + "Contents/MacOS/SEOAIO", what, 0o755},
			entry{app + "Contents/Resources/iconfile.icns", "icon", 0o644}))
	case "windows":
		return zipOf(t, append(notices, entry{"SEOAIO Desktop/SEOAIO.exe", what, 0o755}))
	default:
		return tarOf(t, append(notices, entry{"SEOAIO Desktop/SEOAIO", what, 0o755}))
	}
}

func sumsOf(files map[string][]byte) []byte {
	var b strings.Builder
	for _, name := range []string{"seoaio-desktop-linux.tar.gz", "seoaio-desktop-macos.zip", "seoaio-desktop-windows.zip"} {
		if body, ok := files[name]; ok {
			h := sha256.Sum256(body)
			fmt.Fprintf(&b, "%s  %s\n", hex.EncodeToString(h[:]), name)
		}
	}
	return []byte(b.String())
}

// world is a computer with the running app, and GitHub with a newer release of it.
type world struct {
	system  string
	dir     string
	program string
	target  string
	key     ed25519.PrivateKey
	public  ed25519.PublicKey
	files   map[string][]byte
	checker Checker
	vouched []string
	hosts   []string
	foreign bool
}

func newWorld(t *testing.T, system string) *world {
	t.Helper()
	public, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	// The program finds itself without links (/var is /private/var on macOS).
	dir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	w := &world{system: system, dir: dir, key: key, public: public, files: map[string][]byte{}}
	switch system {
	case "darwin":
		w.target = filepath.Join(dir, "SEOAIO Desktop.app")
		w.program = filepath.Join(w.target, "Contents", "MacOS", "SEOAIO")
		require.NoError(t, os.MkdirAll(filepath.Dir(w.program), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(w.target, "Contents", "Info.plist"), []byte("<old/>"), 0o644))
	case "windows":
		w.target = filepath.Join(dir, "SEOAIO.exe")
		w.program = w.target
	default:
		w.target = filepath.Join(dir, "SEOAIO")
		w.program = w.target
	}
	require.NoError(t, os.WriteFile(w.program, []byte("old"), 0o755))
	name := packages[system]
	w.files[name] = shipped(t, system, "new")
	w.files[sumsFile] = sumsOf(w.files)
	w.files[signatureFile] = Sign(key, tag, w.files[sumsFile])

	s := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		base := "/seoaio/seoaio-desktop/releases/"
		switch {
		case r.URL.Path == "/repos/seoaio/seoaio-desktop/releases":
			page := "http://" + r.Host + base
			if w.foreign {
				page = "http://elsewhere.example" + base
			}
			list := []rel{{Tag: tag, Page: page + "tag/" + tag, Published: "2026-12-23T08:00:00Z"}}
			for file := range w.files {
				list[0].Assets = append(list[0].Assets, asset{Name: file, Download: page + "download/" + tag + "/" + file})
			}
			_ = json.NewEncoder(rw).Encode(list)
		case strings.HasPrefix(r.URL.Path, base+"download/"+tag+"/"):
			// GitHub sends the packages on to another server.
			http.Redirect(rw, r, "/assets/"+strings.TrimPrefix(r.URL.Path, base+"download/"+tag+"/"), http.StatusFound)
		case strings.HasPrefix(r.URL.Path, "/assets/"):
			body, ok := w.files[strings.TrimPrefix(r.URL.Path, "/assets/")]
			if !ok || r.Header.Get("User-Agent") != guard.Agent {
				http.NotFound(rw, r)
				return
			}
			_, _ = rw.Write(body)
		default:
			http.NotFound(rw, r)
		}
	}))
	t.Cleanup(s.Close)
	u, err := url.Parse(s.URL)
	require.NoError(t, err)
	w.hosts = []string{guard.HostPort(u)}
	w.checker = Checker{URL: s.URL + "/repos/seoaio/seoaio-desktop/releases", Pages: s.URL + "/seoaio/seoaio-desktop/releases/", LocalHosts: w.hosts}
	return w
}

func (w *world) installer() Installer {
	return Installer{
		Keys: []ed25519.PublicKey{w.public}, Program: w.program, System: w.system, LocalHosts: w.hosts,
		Vouch: func(_ context.Context, app string) error {
			w.vouched = append(w.vouched, app)
			return nil
		},
	}
}

func (w *world) install(t *testing.T, i Installer) (string, error) {
	t.Helper()
	r, err := w.checker.Check(t.Context(), "1.1.1", w.system)
	require.NoError(t, err)
	require.True(t, r.Newer)
	return i.Install(t.Context(), r)
}

// The running app is as it was, and nothing is left beside it.
func (w *world) unchanged(t *testing.T) {
	t.Helper()
	body, err := os.ReadFile(w.program)
	require.NoError(t, err)
	require.Equal(t, "old", string(body))
	_, err = os.Stat(staging(w.target))
	require.ErrorIs(t, err, fs.ErrNotExist)
	left, err := os.ReadDir(w.dir)
	require.NoError(t, err)
	require.Len(t, left, 1, "only the app")
}

func TestTheNewReleaseTakesThePlaceOfTheApp(t *testing.T) {
	for _, system := range []string{"darwin", "windows", "linux"} {
		t.Run(system, func(t *testing.T) {
			w := newWorld(t, system)
			r, err := w.checker.Check(t.Context(), "1.1.1", system)
			require.NoError(t, err)
			require.True(t, r.Installable)
			require.Equal(t, w.checker.Pages+"download/"+tag+"/"+packages[system], r.Download)

			start, err := w.installer().Install(t.Context(), r)
			require.NoError(t, err)
			require.Equal(t, w.target, start)
			body, err := os.ReadFile(w.program)
			require.NoError(t, err)
			require.Equal(t, "new", string(body))
			if runtime.GOOS != "windows" {
				info, err := os.Stat(w.program)
				require.NoError(t, err)
				require.Equal(t, fs.FileMode(0o755), info.Mode().Perm(), "still runs")
			}
			_, err = os.Stat(staging(w.target))
			require.ErrorIs(t, err, fs.ErrNotExist, "the working folder is gone")

			switch system {
			case "darwin":
				require.Equal(t, []string{filepath.Join(staging(w.target), "new")}, w.vouched, "macOS checked it before it moved in")
				plist, err := os.ReadFile(filepath.Join(w.target, "Contents", "Info.plist"))
				require.NoError(t, err)
				require.Equal(t, "<plist/>", string(plist), "the whole bundle is new")
				_, err = os.Stat(filepath.Join(w.dir, "LICENSE"))
				require.ErrorIs(t, err, fs.ErrNotExist, "only the app comes out of the package")
			case "windows":
				old, err := os.ReadFile(w.target + ".old")
				require.NoError(t, err)
				require.Equal(t, "old", string(old), "the running program was moved aside")
				CleanUp(w.program, system)
				_, err = os.Stat(w.target + ".old")
				require.ErrorIs(t, err, fs.ErrNotExist, "and the new one removes it")
			}
		})
	}
}

// Whatever is wrong with the release, the app stays as it was.
func TestNothingChangesUnlessEverythingIsRight(t *testing.T) {
	other, _, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	_, stranger, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	app := "SEOAIO Desktop/SEOAIO Desktop.app/"
	cases := []struct {
		name   string
		change func(t *testing.T, w *world, i *Installer)
		code   string
	}{
		{"signed by another key", func(_ *testing.T, w *world, _ *Installer) {
			w.files[signatureFile] = Sign(stranger, tag, w.files[sumsFile])
		}, "update.bad_signature"},
		{"signed for another version", func(_ *testing.T, w *world, _ *Installer) {
			w.files[signatureFile] = Sign(w.key, "1.1.9", w.files[sumsFile])
		}, "update.bad_signature"},
		{"no signature at all", func(_ *testing.T, w *world, _ *Installer) {
			w.files[signatureFile] = []byte("not base64!\n")
		}, "update.bad_signature"},
		{"the app trusts other keys", func(_ *testing.T, _ *world, i *Installer) {
			i.Keys = []ed25519.PublicKey{other}
		}, "update.bad_signature"},
		{"package changed after signing", func(t *testing.T, w *world, _ *Installer) {
			w.files["seoaio-desktop-macos.zip"] = shipped(t, "darwin", "evil")
		}, "update.bad_package"},
		{"checksums without the package", func(_ *testing.T, w *world, _ *Installer) {
			w.files[sumsFile] = []byte(strings.Repeat("0", 64) + "  seoaio-desktop-windows.zip\n")
			w.files[signatureFile] = Sign(w.key, tag, w.files[sumsFile])
		}, "update.bad_package"},
		{"a path out of the folder", func(t *testing.T, w *world, _ *Installer) {
			w.resign(t, zipOf(t, []entry{{app + "Contents/MacOS/SEOAIO", "new", 0o755}, {app + "../../../escaped", "x", 0o644}}))
		}, "update.bad_package"},
		{"a link", func(t *testing.T, w *world, _ *Installer) {
			w.resign(t, zipOf(t, []entry{{app + "Contents/MacOS/SEOAIO", "/bin/sh", fs.ModeSymlink | 0o777}}))
		}, "update.bad_package"},
		{"a name twice", func(t *testing.T, w *world, _ *Installer) {
			w.resign(t, zipOf(t, []entry{{app + "Contents/Info.plist", "a", 0o644}, {app + "Contents/Info.plist", "b", 0o644}, {app + "Contents/MacOS/SEOAIO", "new", 0o755}}))
		}, "update.bad_package"},
		{"no program in it", func(t *testing.T, w *world, _ *Installer) {
			w.resign(t, zipOf(t, []entry{{app + "Contents/Info.plist", "<plist/>", 0o644}}))
		}, "update.bad_package"},
		{"not a zip", func(t *testing.T, w *world, _ *Installer) {
			w.resign(t, []byte("<html>GitHub is down</html>"))
		}, "update.bad_package"},
		{"macOS does not vouch for it", func(_ *testing.T, _ *world, i *Installer) {
			i.Vouch = func(context.Context, string) error {
				return errors.New("code failed to satisfy specified code requirement(s)")
			}
		}, "update.not_ours"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t, "darwin")
			i := w.installer()
			c.change(t, w, &i)
			_, err := w.install(t, i)
			require.Equal(t, c.code, fault.CodeOf(err), "%v", err)
			w.unchanged(t)
		})
	}
}

// resign makes the package of macOS what a thief with the key would ship.
func (w *world) resign(t *testing.T, pack []byte) {
	t.Helper()
	w.files["seoaio-desktop-macos.zip"] = pack
	delete(w.files, sumsFile)
	w.files[sumsFile] = sumsOf(w.files)
	w.files[signatureFile] = Sign(w.key, tag, w.files[sumsFile])
}

func TestThePackageOfLinuxHoldsOnlyFiles(t *testing.T) {
	w := newWorld(t, "linux")
	w.files["seoaio-desktop-linux.tar.gz"] = tarOf(t, []entry{{"SEOAIO Desktop/SEOAIO", "/bin/sh", fs.ModeSymlink | 0o777}})
	delete(w.files, sumsFile)
	w.files[sumsFile] = sumsOf(w.files)
	w.files[signatureFile] = Sign(w.key, tag, w.files[sumsFile])
	_, err := w.install(t, w.installer())
	require.Equal(t, "update.bad_package", fault.CodeOf(err))
	w.unchanged(t)
}

// Without signed checksums, or from another server, the release is only offered for download.
func TestOnlySignedPackagesOfTheAppAreInstalled(t *testing.T) {
	w := newWorld(t, "darwin")
	delete(w.files, signatureFile)
	r, err := w.checker.Check(t.Context(), "1.1.1", "darwin")
	require.NoError(t, err)
	require.False(t, r.Installable)
	_, err = w.installer().Install(t.Context(), r)
	require.Equal(t, "update.no_package", fault.CodeOf(err))

	w = newWorld(t, "darwin")
	w.foreign = true
	r, err = w.checker.Check(t.Context(), "1.1.1", "darwin")
	require.NoError(t, err)
	require.False(t, r.Installable)
	require.Equal(t, w.checker.Pages, r.Download)

	// A release made for another system has no package here.
	w = newWorld(t, "windows")
	r, err = w.checker.Check(t.Context(), "1.1.1", "linux")
	require.NoError(t, err)
	require.False(t, r.Installable)
	w.unchanged(t)
}

func TestWhereTheAppCannotBeReplaced(t *testing.T) {
	w := newWorld(t, "darwin")
	i := w.installer()
	i.Program = filepath.Join(w.dir, "AppTranslocation", "ABC", "d", "SEOAIO Desktop.app", "Contents", "MacOS", "SEOAIO")
	require.NoError(t, os.MkdirAll(filepath.Dir(i.Program), 0o755))
	require.NoError(t, os.WriteFile(i.Program, []byte("old"), 0o755))
	_, err := w.install(t, i)
	require.Equal(t, "update.move_first", fault.CodeOf(err))

	i = w.installer()
	i.Program = filepath.Join(w.dir, "loose", "SEOAIO")
	require.NoError(t, os.MkdirAll(filepath.Dir(i.Program), 0o755))
	require.NoError(t, os.WriteFile(i.Program, []byte("old"), 0o755))
	_, err = w.install(t, i)
	require.Equal(t, "update.not_found", fault.CodeOf(err), "not inside an app bundle")

	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		return
	}
	w = newWorld(t, "linux")
	require.NoError(t, os.Chmod(w.dir, 0o555))
	t.Cleanup(func() { _ = os.Chmod(w.dir, 0o755) })
	_, err = w.install(t, w.installer())
	require.Equal(t, "update.cannot_write", fault.CodeOf(err))
}

func TestSignatures(t *testing.T) {
	public, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	sums := []byte("abc  seoaio-desktop-macos.zip\n")
	sig := Sign(key, "v1.2.0", sums)
	require.NoError(t, verify([]ed25519.PublicKey{public}, "1.2.0", sums, sig), "with or without v")
	require.ErrorIs(t, verify([]ed25519.PublicKey{public}, "1.2.1", sums, sig), ErrBadSignature)
	require.ErrorIs(t, verify([]ed25519.PublicKey{public}, "1.2.0", append(sums, ' '), sig), ErrBadSignature)
	require.Equal(t, "SEOAIO Desktop 1.2.0\nabc  seoaio-desktop-macos.zip\n", string(Message("v1.2.0", sums)))

	list, err := appKeys()
	require.NoError(t, err)
	require.NotEmpty(t, list, "the app trusts its key")
	require.ErrorIs(t, Verify("1.2.0", sums, sig), ErrBadSignature, "not with a key made here")

	hash := strings.Repeat("ab", 32)
	for line, want := range map[string]bool{
		hash + "  seoaio-desktop-macos.zip": true, hash + " *seoaio-desktop-macos.zip": true, strings.ToUpper(hash) + "  seoaio-desktop-macos.zip": true,
		hash[:62] + "  seoaio-desktop-macos.zip": false, hash + "  seoaio-desktop-macos.zip.old": false, strings.Repeat("zz", 32) + "  seoaio-desktop-macos.zip": false,
	} {
		_, ok := sumOf([]byte("other\n"+line+"\n"), "seoaio-desktop-macos.zip")
		require.Equal(t, want, ok, line)
	}
}

// The new copy of the app waits until the old one has ended, and no longer than the limit.
func TestTheNewCopyWaitsForTheOldOne(t *testing.T) {
	if os.Getenv("SEOAIO_TEST_SLEEP") != "" {
		return
	}
	sleeper := func(d time.Duration) *exec.Cmd {
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestSleeper$")
		cmd.Env = append(os.Environ(), "SEOAIO_TEST_SLEEP="+d.String())
		require.NoError(t, cmd.Start())
		return cmd
	}
	cmd := sleeper(400 * time.Millisecond)
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	begin := time.Now()
	Settle([]string{"--other", AfterFlag + strconv.Itoa(cmd.Process.Pid)})
	require.GreaterOrEqual(t, time.Since(begin), 250*time.Millisecond, "waited")
	require.NoError(t, <-done)

	begin = time.Now()
	awaitExit(cmd.Process.Pid, 5*time.Second)
	require.Less(t, time.Since(begin), 2*time.Second, "an ended process is not waited for")

	cmd = sleeper(time.Minute)
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	begin = time.Now()
	awaitExit(cmd.Process.Pid, 300*time.Millisecond)
	took := time.Since(begin)
	require.GreaterOrEqual(t, took, 250*time.Millisecond)
	require.Less(t, took, 10*time.Second, "the limit holds")
}

// TestSleeper is the old copy of TestTheNewCopyWaitsForTheOldOne.
func TestSleeper(t *testing.T) {
	d, err := time.ParseDuration(os.Getenv("SEOAIO_TEST_SLEEP"))
	if err != nil {
		t.Skip("started by TestTheNewCopyWaitsForTheOldOne only")
	}
	time.Sleep(d)
}

func TestRestartNeedsTheProgram(t *testing.T) {
	err := Installer{System: "linux"}.Restart(filepath.Join(t.TempDir(), "missing"))
	require.Error(t, err)
}

// On a Mac, codesign and Gatekeeper refuse an app that SEOAIO did not sign. With
// SEOAIO_TEST_MACOS_PACKAGE set to a released package for macOS, that package is installed the
// way the app does it, with the checks of macOS.
func TestMacOSVouchesOnlyForTheAppOfSEOAIO(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("the checks of macOS")
	}
	fake := filepath.Join(t.TempDir(), "SEOAIO Desktop.app")
	require.NoError(t, os.MkdirAll(filepath.Join(fake, "Contents", "MacOS"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(fake, "Contents", "MacOS", "SEOAIO"), []byte("#!/bin/sh\n"), 0o755))
	require.Error(t, vouchMac(t.Context(), fake))

	real := os.Getenv("SEOAIO_TEST_MACOS_PACKAGE")
	if real == "" {
		return
	}
	pack, err := os.ReadFile(real)
	require.NoError(t, err)
	w := newWorld(t, "darwin")
	w.resign(t, pack)
	i := w.installer()
	i.Vouch = nil
	start, err := w.install(t, i)
	require.NoError(t, err)
	require.NoError(t, vouchMac(t.Context(), start), "what moved in is the signed app")
	body, err := os.ReadFile(w.program)
	require.NoError(t, err)
	require.NotEqual(t, "old", string(body))
}
