package assistant

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"seoaio/desktop/internal/fault"
)

// maker is what the app knows about a tool: its program and how to talk to it. The arguments
// are fixed; what the person writes goes only over the standard input.
type maker struct {
	id, name string
	programs []string // names of the program, the best first
	page     string
	status   []string // asks who is signed in
	signIn   []string // signs in through the browser
	write    []string // writes one text, without tools, files or a saved session
	told     string   // the argument before what the tool is told first; empty when that goes with the text
	profiles bool
	input    func(text string) string
	// delta reads what a line of the output adds to the answer, for tools that show it while they write.
	delta  func(line string) string
	who    func(got result) (State, string, string)
	answer func(name string, got result) (string, error)
}

// noTools keeps Antigravity to answering: it asks before every tool, nobody is there to agree,
// and the rules refuse first.
const noTools = `{"agentMode":"","toolPermission":"strict","permissions":{"deny":["command(*)","write_file(*)","read_file(*)","read_url(*)","mcp(*)"]}}`

// The flags were read from the documentation of the makers and tried with Claude Code 2.1.357,
// Cursor CLI 2026.12.23 (also after its switch to Grok Build 2.0.25) and Antigravity CLI 1.6.4 on 28 December 2026.
var makers = []maker{
	{
		id: "claude", name: "Claude Code", programs: []string{"claude"}, profiles: true,
		page:   "https://code.claude.com/docs/en/setup",
		status: []string{"auth", "status"},
		signIn: []string{"auth", "login"},
		// Safe mode leaves out hooks, plugins, skills and CLAUDE.md, but keeps the sign-in.
		write: []string{
			"-p", "--output-format", "stream-json", "--verbose", "--include-partial-messages", "--tools", "", "--safe-mode", "--strict-mcp-config",
			"--disable-slash-commands", "--no-session-persistence",
		},
		told:  "--system-prompt",
		input: plain, delta: claudeDelta,
		who: claudeWho, answer: claudeAnswer,
	},
	{
		id: "cursor", name: "Cursor", programs: []string{"cursor-agent"},
		page:   "https://cursor.com/cli",
		status: []string{"status", "--format", "json"},
		signIn: []string{"login"},
		// Ask mode only reads and answers.
		write: []string{"-p", "--output-format", "json", "--mode", "ask", "--trust", "--sandbox", "enabled"},
		input: plain,
		who:   cursorWho, answer: cursorAnswer,
	},
	{
		id: "antigravity", name: "Antigravity", programs: []string{"agy"},
		page:   "https://antigravity.google/docs/cli/install",
		status: []string{"login", "--status"},
		signIn: []string{"login"},
		write: []string{
			"--input-format", "stream-json", "--output-format", "stream-json", "--no-server", "--sandbox", "--disable-slash-commands", "--settings", noTools,
		},
		input: antigravityInput, delta: antigravityDelta,
		who: antigravityWho, answer: antigravityAnswer,
	},
}

// talk is how a tool gets one text: its arguments and what goes over the standard input.
func (m maker) talk(system, prompt string) ([]string, string) {
	if m.told != "" {
		return append(slices.Clone(m.write), m.told, system), m.input(prompt)
	}
	return m.write, m.input(system + "\n\n" + prompt)
}

func plain(text string) string { return text }

func toolName(id string) string {
	m, _ := byID(id)
	return m.name
}

// switched tells that the program of Cursor became Grok Build, as "update --channel grok" does:
// it takes the same arguments, but signs in to Grok.
func switched(program string) bool {
	real, err := filepath.EvalSymlinks(program)
	return err == nil && slices.Contains(strings.Split(filepath.ToSlash(real), "/"), ".grok")
}

func byID(id string) (maker, bool) {
	i := slices.IndexFunc(makers, func(m maker) bool { return m.id == id })
	if i < 0 {
		return maker{}, false
	}
	return makers[i], true
}

// env points a tool to the folder of an account.
func (m maker) env(profile string) []string {
	if profile == "" {
		return nil
	}
	return []string{"CLAUDE_CONFIG_DIR=" + profile}
}

// command signs in from a terminal.
func (m maker) command(profile string) string {
	c := strings.Join(append([]string{m.programs[0]}, m.signIn...), " ")
	if profile != "" && os.PathSeparator == '/' {
		return "CLAUDE_CONFIG_DIR='" + strings.ReplaceAll(profile, "'", `'\''`) + "' " + c
	}
	return c
}

// profiles lists the accounts of Claude Code on this computer: the usual one and every folder
// ~/.claude-<name> that Claude Code has used. Only names are read, nothing inside.
func (s *Service) profiles() []Profile {
	out := []Profile{{}}
	found, _ := filepath.Glob(filepath.Join(s.Home, ".claude-*", ".claude.json"))
	for _, f := range found {
		dir := filepath.Dir(f)
		out = append(out, Profile{Name: strings.TrimPrefix(filepath.Base(dir), ".claude-"), Dir: dir})
	}
	return out
}

func claudeWho(got result) (State, string, string) {
	var v struct {
		LoggedIn *bool  `json:"loggedIn"`
		Email    string `json:"email"`
		Plan     string `json:"subscriptionType"`
	}
	if json.Unmarshal([]byte(got.out), &v) != nil || v.LoggedIn == nil {
		return Unknown, "", ""
	}
	if !*v.LoggedIn {
		return SignedOut, "", ""
	}
	return Ready, v.Email, v.Plan
}

func cursorWho(got result) (State, string, string) {
	var v struct {
		In *bool `json:"isAuthenticated"`
	}
	if json.Unmarshal([]byte(got.out), &v) != nil || v.In == nil {
		return Unknown, "", ""
	}
	if !*v.In {
		return SignedOut, "", ""
	}
	return Ready, email(got.out), ""
}

// Antigravity says it with its exit code.
func antigravityWho(got result) (State, string, string) {
	switch {
	case got.err == nil:
		return Ready, email(got.out + " " + got.errs), ""
	case strings.Contains(strings.ToLower(got.out+got.errs), "not signed in"):
		return SignedOut, "", ""
	}
	return Unknown, "", ""
}

var address = regexp.MustCompile(`[\w.+-]+@[\w-]+(\.[\w-]+)+`)

func email(text string) string { return address.FindString(text) }

func claudeAnswer(name string, got result) (string, error) {
	var v struct {
		Type    string `json:"type"`
		IsError bool   `json:"is_error"`
		Result  string `json:"result"`
	}
	if !lastJSON(got.out, &v, func() bool { return v.Type == "result" }) {
		return "", refused(name, got, "")
	}
	if v.IsError {
		return "", refused(name, got, v.Result)
	}
	return v.Result, nil
}

func claudeDelta(line string) string {
	var v struct {
		Type  string `json:"type"`
		Event struct {
			Type  string `json:"type"`
			Delta struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"delta"`
		} `json:"event"`
	}
	if json.Unmarshal([]byte(line), &v) != nil || v.Type != "stream_event" || v.Event.Delta.Type != "text_delta" {
		return ""
	}
	return v.Event.Delta.Text
}

func antigravityDelta(line string) string {
	var v struct {
		Event string `json:"event"`
		Step  struct {
			Text string `json:"text_delta"`
		} `json:"step_update"`
	}
	if json.Unmarshal([]byte(line), &v) != nil || v.Event != "step_update" {
		return ""
	}
	return v.Step.Text
}

// Cursor answers in the same shape.
func cursorAnswer(name string, got result) (string, error) { return claudeAnswer(name, got) }

func antigravityInput(text string) string {
	type message struct {
		Content string `json:"content"`
	}
	line, _ := json.Marshal(struct {
		Event   string  `json:"event"`
		Message message `json:"message"`
	}{"user", message{text}})
	return string(line) + "\n"
}

func antigravityAnswer(name string, got result) (string, error) {
	var v struct {
		Event  string `json:"event"`
		Result struct {
			Status   string `json:"status"`
			Response string `json:"response"`
			Error    string `json:"error"`
		} `json:"result"`
	}
	if !lastJSON(got.out, &v, func() bool { return v.Event == "result" }) {
		return "", refused(name, got, "")
	}
	if v.Result.Status != "SUCCESS" {
		return "", refused(name, got, v.Result.Error)
	}
	return v.Result.Response, nil
}

// lastJSON reads the last wanted object into v: a line, or an object over several lines, which
// is what stands between the first and the last brace.
func lastJSON[T any](out string, v *T, wanted func() bool) bool {
	parts := strings.Split(strings.TrimSpace(out), "\n")
	if from, to := strings.Index(out, "{"), strings.LastIndex(out, "}"); from >= 0 && from < to {
		parts = append(parts, out[from:to+1])
	}
	for _, line := range slices.Backward(parts) {
		var next T
		if json.Unmarshal([]byte(line), &next) != nil {
			continue
		}
		if *v = next; wanted() {
			return true
		}
	}
	return false
}

var (
	signedOut = regexp.MustCompile(`(?i)not (logged|signed) in|authentication (required|failed)|please run .{0,3}(/login|agent login)|no_credential`)
	tooOld    = regexp.MustCompile(`(?i)unknown option|flags? provided but not defined|unrecognized (option|argument)`)
	colours   = regexp.MustCompile("\x1b\\[[0-9;]*m")
)

// refused explains why a tool wrote nothing, in its own words when they say more: a limit that
// is used up, a plan that has ended.
func refused(name string, got result, reason string) error {
	if strings.TrimSpace(reason) == "" {
		reason = got.errs
	}
	if strings.TrimSpace(reason) == "" {
		reason = got.out
	}
	reason = colours.ReplaceAllString(reason, "")
	cause := got.err
	if cause == nil {
		cause = errors.New("no answer")
	}
	switch {
	case signedOut.MatchString(reason):
		return fault.New("assistant.signed_out", name).WithCause(cause)
	case tooOld.MatchString(reason):
		return fault.New("assistant.too_old", name).WithCause(cause)
	}
	return fault.New("assistant.failed", name, clip(reason, 300)).WithCause(cause)
}
