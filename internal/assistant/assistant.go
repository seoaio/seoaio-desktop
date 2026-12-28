// Package assistant has the AI tools that the person already has on this computer write for
// them: Claude Code, Cursor and Antigravity. The app starts the program of the tool as its
// maker published it, hands it one text over its standard input and reads the answer.
//
// Signing in belongs to the tool: the app starts the tool's own sign-in, which opens the
// browser, and asks the tool whether somebody is signed in. It never reads, keeps or sends
// the keys of a tool, and what a tool costs is between the person and its maker.
package assistant

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"seoaio/desktop/internal/fault"
)

// State says whether a tool can write.
type State string

// States of a tool.
const (
	Missing   State = "missing"    // the program is not on this computer
	SignedOut State = "signed_out" // it is, and nobody is signed in
	Ready     State = "ready"
	Unknown   State = "unknown" // it did not say who is signed in; writing may still work
)

const (
	// askTime is how long a tool may take to say who is signed in, signInTime how long the
	// person may take in the browser, writeTime how long a tool may write.
	askTime    = 20 * time.Second
	signInTime = 10 * time.Minute
	writeTime  = 10 * time.Minute
)

// Tool is an AI tool as the interface shows it.
type Tool struct {
	ID    string `json:"id" ts_type:"'claude' | 'cursor' | 'antigravity'"`
	Name  string `json:"name"`
	State State  `json:"state" ts_type:"'missing' | 'signed_out' | 'ready' | 'unknown'"`
	// Account is the email of who is signed in, when the tool tells.
	Account string `json:"account"`
	// Plan is the plan of that account in the words of the tool, when it tells.
	Plan string `json:"plan"`
	// Page explains how to install the tool, on the website of its maker.
	Page string `json:"page"`
	// Command signs in from a terminal, for when the app cannot.
	Command string `json:"command"`
	// Switched tells that the command of Cursor on this computer now runs Grok Build.
	Switched bool `json:"switched"`
	// Profiles are the separate accounts the tool keeps on this computer, by folder. The first
	// is the usual one, with an empty folder. Only Claude Code has them.
	Profiles []Profile `json:"profiles"`
	// Profile is the folder of the one in use.
	Profile string `json:"profile"`
}

// Profile is a folder in which a tool keeps an account of its own.
type Profile struct {
	Name string `json:"name"`
	Dir  string `json:"dir"`
}

// Overview is every tool and the one that wrote last.
type Overview struct {
	Tools []Tool `json:"tools"`
	Last  string `json:"last"`
}

// Text is what a tool wrote.
type Text struct {
	Title string   `json:"title"`
	Body  string   `json:"body"`
	Tags  []string `json:"tags"`
}

// Service finds and runs the tools.
type Service struct {
	DB *sql.DB
	// Dir is an empty folder of the app: a tool works there, so that it finds no project and
	// no instructions of one.
	Dir string
	// Home is the home folder of the person.
	Home string
	// Path lists the folders to look for programs in; nil means the usual ones.
	Path []string

	mu      sync.Mutex
	writing context.CancelFunc
	signing context.CancelFunc
}

// List tells which tools are here and who is signed in. It starts the program of each to ask.
func (s *Service) List(ctx context.Context) (Overview, error) {
	last, err := s.setting(ctx, "assistant")
	if err != nil {
		return Overview{}, err
	}
	out := Overview{Tools: make([]Tool, len(makers)), Last: last}
	errs := make([]error, len(makers))
	var wait sync.WaitGroup
	for i, m := range makers {
		wait.Go(func() { out.Tools[i], errs[i] = s.look(ctx, m) })
	}
	wait.Wait()
	return out, errors.Join(errs...)
}

// look asks one tool who is signed in.
func (s *Service) look(ctx context.Context, m maker) (Tool, error) {
	t := Tool{ID: m.id, Name: m.name, State: Missing, Page: m.page, Profiles: []Profile{}}
	program, found := s.find(m)
	if !found {
		return t, nil
	}
	profile, err := s.profile(ctx, m)
	if err != nil {
		return Tool{}, err
	}
	if m.profiles {
		t.Profiles, t.Profile = s.profiles(), profile
	}
	t.Command, t.Switched = m.command(profile), m.id == "cursor" && switched(program)
	ctx, stop := context.WithTimeout(ctx, askTime)
	defer stop()
	got := s.run(ctx, call{program: program, args: m.status, env: m.env(profile)})
	t.State, t.Account, t.Plan = m.who(got)
	return t, nil
}

// SignIn starts the sign-in of a tool, which opens the browser, and waits until it is done.
func (s *Service) SignIn(ctx context.Context, id string) (Tool, error) {
	m, program, profile, err := s.tool(ctx, id)
	if err != nil {
		return Tool{}, err
	}
	run, stop := context.WithTimeout(ctx, signInTime)
	defer stop()
	if !s.begin(&s.signing, stop) {
		return Tool{}, fault.New("assistant.signing_in")
	}
	defer s.end(&s.signing)
	got := s.run(run, call{program: program, args: m.signIn, env: m.env(profile)})
	if errors.Is(run.Err(), context.Canceled) {
		return Tool{}, fault.New("assistant.stopped")
	}
	// The tool is asked again: how its sign-in ended says less than who is signed in now.
	t, err := s.look(ctx, m)
	if err != nil {
		return Tool{}, err
	}
	if t.State != Ready && (t.State != Unknown || got.err != nil) {
		return Tool{}, fault.New("assistant.not_signed_in", m.name)
	}
	return t, nil
}

// CancelSignIn stops waiting for the browser.
func (s *Service) CancelSignIn() { s.cancel(&s.signing) }

// ChooseProfile makes Claude Code work with another account of this computer. Only a folder
// that Profiles lists can be chosen.
func (s *Service) ChooseProfile(ctx context.Context, id, dir string) (Tool, error) {
	m, ok := byID(id)
	if !ok || !m.profiles || !slices.ContainsFunc(s.profiles(), func(p Profile) bool { return p.Dir == dir }) {
		return Tool{}, fault.New("assistant.unknown")
	}
	if err := s.set(ctx, "assistant_profile_"+m.id, dir); err != nil {
		return Tool{}, err
	}
	return s.look(ctx, m)
}

// Write has a tool write one text for a place.
func (s *Service) Write(ctx context.Context, id string, t Task) (Text, error) {
	var out Text
	err := s.ask(ctx, id, func(ask asking) error {
		answer, err := ask(system, t.prompt(), nil)
		if err != nil {
			return err
		}
		var ok bool
		if out, ok = parse(answer); !ok {
			return fault.New("assistant.bad_answer", toolName(id))
		}
		return nil
	})
	return out, err
}

// asking gives a tool one text and returns its answer; seen hears what is added to the answer.
type asking func(system, prompt string, seen func(delta string)) (string, error)

// ask lets work talk to one tool. One text is written at a time, over all tools.
func (s *Service) ask(ctx context.Context, id string, work func(asking) error) error {
	m, program, profile, err := s.tool(ctx, id)
	if err != nil {
		return err
	}
	run, stop := context.WithTimeout(ctx, writeTime)
	defer stop()
	if !s.begin(&s.writing, stop) {
		return fault.New("assistant.busy")
	}
	defer s.end(&s.writing)
	err = work(func(system, prompt string, seen func(string)) (string, error) {
		args, input := m.talk(system, prompt)
		c := call{program: program, args: args, env: m.env(profile), input: input}
		if seen != nil && m.delta != nil {
			c.line = func(line string) {
				if d := m.delta(line); d != "" {
					seen(d)
				}
			}
		}
		got := s.run(run, c)
		switch {
		case errors.Is(run.Err(), context.DeadlineExceeded):
			return "", fault.New("assistant.too_slow", m.name)
		case run.Err() != nil:
			return "", fault.New("assistant.stopped")
		}
		return m.answer(m.name, got)
	})
	if err != nil {
		return err
	}
	return s.set(ctx, "assistant", m.id)
}

// Stop ends what is being written. Nothing of it is kept.
func (s *Service) Stop() { s.cancel(&s.writing) }

// tool finds the program of a tool and the account it works with.
func (s *Service) tool(ctx context.Context, id string) (maker, string, string, error) {
	m, ok := byID(id)
	if !ok {
		return maker{}, "", "", fault.New("assistant.unknown")
	}
	program, found := s.find(m)
	if !found {
		return maker{}, "", "", fault.New("assistant.missing", m.name)
	}
	profile, err := s.profile(ctx, m)
	return m, program, profile, err
}

func (s *Service) begin(slot *context.CancelFunc, stop context.CancelFunc) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if *slot != nil {
		return false
	}
	*slot = stop
	return true
}

func (s *Service) end(slot *context.CancelFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	*slot = nil
}

func (s *Service) cancel(slot *context.CancelFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if *slot != nil {
		(*slot)()
	}
}

// profile is the folder of the account in use, or empty for the usual one. A folder that is
// gone counts as the usual one.
func (s *Service) profile(ctx context.Context, m maker) (string, error) {
	if !m.profiles {
		return "", nil
	}
	dir, err := s.setting(ctx, "assistant_profile_"+m.id)
	if err != nil || !slices.ContainsFunc(s.profiles(), func(p Profile) bool { return p.Dir == dir }) {
		return "", err
	}
	return dir, nil
}

func (s *Service) setting(ctx context.Context, key string) (string, error) {
	var v string
	err := s.DB.QueryRowContext(ctx, "SELECT value FROM setting WHERE key = ?", key).Scan(&v)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("read setting: %w", err)
	}
	return v, nil
}

func (s *Service) set(ctx context.Context, key, value string) error {
	_, err := s.DB.ExecContext(ctx, "INSERT INTO setting (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value", key, value)
	if err != nil {
		return fmt.Errorf("save setting: %w", err)
	}
	return nil
}

// clip shortens a text of a tool for the interface.
func clip(s string, most int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > most {
		return string(r[:most-1]) + "…"
	}
	return s
}
