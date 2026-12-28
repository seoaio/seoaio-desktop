package assistant

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

// most is how much of what a tool prints is read, in bytes. A tool that shows its answer word
// by word prints it many times over.
const most = 64 << 20

// call is one run of a tool.
type call struct {
	program string
	args    []string
	env     []string
	input   string
	line    func(line string) // hears every line of the output as it comes, when set
}

// result is what a run left behind.
type result struct {
	out, errs string
	err       error
}

// run starts a tool in the empty folder of the app and waits for its end. When ctx ends, the
// tool and everything it started end too.
func (s *Service) run(ctx context.Context, c call) result {
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return result{err: err}
	}
	var errs limited
	out := lines{hear: c.line}
	cmd := exec.CommandContext(ctx, c.program, c.args...) //nolint:gosec // G204: a tool found in its usual place, with fixed arguments.
	cmd.Dir, cmd.Env = s.Dir, append(environment(os.Environ(), s.path(), filepath.Dir(c.program)), c.env...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(c.input), &out, &errs
	cmd.WaitDelay = 5 * time.Second
	alone(cmd)
	err := cmd.Run()
	return result{out: out.String(), errs: errs.String(), err: err}
}

// limited keeps the first part of an endless output and drops the rest.
// The buffer is not embedded: its ReadFrom would take the output past Write.
type limited struct{ kept bytes.Buffer }

func (l *limited) Write(p []byte) (int, error) {
	if room := most - l.kept.Len(); room > 0 {
		l.kept.Write(p[:min(room, len(p))])
	}
	return len(p), nil
}

func (l *limited) String() string { return l.kept.String() }

// lines keeps an output and passes on its lines as they are complete.
type lines struct {
	limited
	hear func(line string)
	open []byte
}

func (l *lines) Write(p []byte) (int, error) {
	if l.hear != nil {
		l.open = append(l.open, p...)
		for {
			at := bytes.IndexByte(l.open, '\n')
			if at < 0 {
				break
			}
			l.hear(string(l.open[:at]))
			l.open = l.open[at+1:]
		}
	}
	return l.limited.Write(p)
}

// environment is what a tool gets: that of the app, with the folders of programs, which an app
// started with a double click lacks. When the app was started from a session of Claude Code,
// the names of that session stay out, or the tool would take itself for a part of it.
func environment(own, path []string, dir string) []string {
	out := []string{}
	for _, kv := range own {
		key, _, _ := strings.Cut(kv, "=")
		session := key == "CLAUDECODE" || strings.HasPrefix(key, "CLAUDE_") && !strings.HasPrefix(key, "CLAUDE_CODE_USE_")
		if !session && !strings.EqualFold(key, "PATH") {
			out = append(out, kv)
		}
	}
	return append(out, "PATH="+strings.Join(append([]string{dir}, path...), string(os.PathListSeparator)), "NO_COLOR=1")
}

// path lists the folders where programs are: those of the system and those the installers of
// the tools use.
func (s *Service) path() []string {
	if s.Path != nil {
		return s.Path
	}
	out := filepath.SplitList(os.Getenv("PATH"))
	more := []string{filepath.Join(s.Home, ".local", "bin"), filepath.Join(s.Home, ".bun", "bin"), filepath.Join(s.Home, ".npm-global", "bin")}
	if runtime.GOOS == "windows" {
		local, roaming := os.Getenv("LOCALAPPDATA"), os.Getenv("APPDATA")
		more = append(more, filepath.Join(local, "cursor-agent"), filepath.Join(local, "agy", "bin"), filepath.Join(roaming, "npm"))
	} else {
		more = append(more, "/opt/homebrew/bin", "/usr/local/bin", "/usr/bin", "/bin")
		node, _ := filepath.Glob(filepath.Join(s.Home, ".nvm", "versions", "node", "*", "bin"))
		slices.Reverse(node)
		more = append(more, node...)
	}
	for _, dir := range more {
		if !slices.Contains(out, dir) {
			out = append(out, dir)
		}
	}
	return slices.DeleteFunc(out, func(dir string) bool { return !filepath.IsAbs(dir) })
}

// find looks for the program of a tool.
func (s *Service) find(m maker) (string, bool) {
	ends := []string{""}
	if runtime.GOOS == "windows" {
		ends = []string{".exe", ".cmd", ".bat"}
	}
	for _, name := range m.programs {
		for _, dir := range s.path() {
			for _, end := range ends {
				file := filepath.Join(dir, name+end)
				if info, err := os.Stat(file); err == nil && info.Mode().IsRegular() && (runtime.GOOS == "windows" || info.Mode()&0o111 != 0) {
					return file, true
				}
			}
		}
	}
	return "", false
}
