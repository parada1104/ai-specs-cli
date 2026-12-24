// Package machine is the machine layer behind `ai-specs setup`: one global
// "ai-specs" skill, copied into the coding agents the user chooses. It is
// independent of a project's [agents].enabled.
package machine

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	assets "ai-specs.dev/ai-specs"
)

// Agent is one coding agent that can hold the skill.
type Agent struct {
	ID string
	// Invoke is what the user types in the agent to start the skill.
	Invoke string
	// Reads names the other agents whose skills folder this one also reads.
	Reads []string
	// dir is the skills folder and config the folder that shows the agent is
	// here, both under the user's home unless an environment variable moves them.
	dir, config []string
	// homeVar replaces the first homeDepth elements of dir and config.
	homeVar   string
	homeDepth int
	binaries  []string
	// ownCopy: not served by the shared folder even though it may read it.
	ownCopy bool
}

// shared is the agent that owns ~/.agents/skills, which every agent but claude reads.
// Precedence between folders varies by agent, so all copies must stay identical.
const shared = "codex"

var agents = []Agent{
	{ID: "claude", Invoke: "/ai-specs init", ownCopy: true, dir: []string{".claude", "skills"}, config: []string{".claude"},
		homeVar: "CLAUDE_CONFIG_DIR", homeDepth: 1, binaries: []string{"claude"}},
	{ID: "codex", Invoke: "$ai-specs init", dir: []string{".agents", "skills"}, config: []string{".codex"},
		binaries: []string{"codex"}},
	{ID: "pi", Invoke: "/skill:ai-specs init", Reads: []string{shared}, dir: []string{".pi", "agent", "skills"},
		config: []string{".pi"}, binaries: []string{"pi"}},
	{ID: "omp", Invoke: "/skill:ai-specs init", Reads: []string{shared}, dir: []string{".omp", "agent", "skills"},
		config: []string{".omp"}, binaries: []string{"omp"}},
	{ID: "opencode", Invoke: "@ai-specs init (choose it from the list; in OpenCode 1.x type /ai-specs init)", Reads: []string{shared, "claude"}, dir: []string{".config", "opencode", "skills"},
		config: []string{".config", "opencode"}, homeVar: "XDG_CONFIG_HOME", homeDepth: 1, binaries: []string{"opencode"}},
	{ID: "cursor", Invoke: "/ai-specs init", Reads: []string{shared, "claude"}, dir: []string{".cursor", "skills"},
		config: []string{".cursor"}, binaries: []string{"cursor", "cursor-agent"}},
	{ID: "gemini", Invoke: "/ai-specs init", Reads: []string{shared}, dir: []string{".gemini", "skills"},
		config: []string{".gemini"}, binaries: []string{"gemini"}},
	{ID: "copilot", Invoke: "/ai-specs init", Reads: []string{shared}, dir: []string{".copilot", "skills"},
		config: []string{".copilot"}, binaries: []string{"copilot"}},
	// Antigravity's IDE does not document ~/.agents/skills, only its CLI reads
	// these other folders.
	{ID: "antigravity", Invoke: "/ai-specs init", ownCopy: true, Reads: []string{shared, "gemini"}, dir: []string{".gemini", "config", "skills"},
		config: []string{".gemini", "antigravity"}, binaries: []string{"antigravity", "agy"}},
}

// Agents returns the supported agents in display order.
func Agents() []Agent { return agents }

// IDs returns the supported agent names in display order.
func IDs() []string {
	ids := make([]string, len(agents))
	for i, a := range agents {
		ids[i] = a.ID
	}
	return ids
}

// Env is what the machine layer reads from the host.
type Env struct {
	UserHome string
	AIHome   string // AI_SPECS_HOME, where setup.json lives
	Version  string
	Skill    []byte
	Getenv   func(string) string
	LookPath func(string) (string, error)
}

// NewEnv resolves the running process's environment for the home aiHome.
func NewEnv(aiHome string) (Env, error) {
	user, err := os.UserHomeDir()
	if err != nil {
		return Env{}, err
	}
	skill, err := assets.Read("templates", "machine-skill/SKILL.md")
	if err != nil {
		return Env{}, err
	}
	version, _ := os.ReadFile(filepath.Join(aiHome, "VERSION"))
	return Env{UserHome: user, AIHome: aiHome, Version: strings.TrimSpace(string(version)),
		Skill: skill, Getenv: os.Getenv, LookPath: exec.LookPath}, nil
}

func (e Env) resolve(a Agent, parts []string) string {
	if a.homeVar != "" {
		if base := e.Getenv(a.homeVar); base != "" {
			return filepath.Join(append([]string{base}, parts[a.homeDepth:]...)...)
		}
	}
	return filepath.Join(append([]string{e.UserHome}, parts...)...)
}

// Folder is the agent's own skills folder.
func (e Env) Folder(a Agent) string { return e.resolve(a, a.dir) }

// Detected reports whether the agent's config folder exists or its binary is on PATH.
func (e Env) Detected(a Agent) bool {
	if fi, err := os.Stat(e.resolve(a, a.config)); err == nil && fi.IsDir() {
		return true
	}
	return slices.ContainsFunc(a.binaries, func(name string) bool {
		_, err := e.LookPath(name)
		return err == nil
	})
}

// AnyDetected reports whether there is an agent on this machine to offer.
func (e Env) AnyDetected() bool { return slices.ContainsFunc(agents, e.Detected) }

// destination is the file that gives agent a the skill when chosen is the choice.
func (e Env) destination(a Agent, chosen []string) string {
	if !a.ownCopy && slices.Contains(chosen, a.ID) && slices.Contains(chosen, shared) {
		a = agents[slices.IndexFunc(agents, func(x Agent) bool { return x.ID == shared })]
	}
	return filepath.Join(e.Folder(a), "ai-specs", "SKILL.md")
}

// location is where agent a has its copy: its destination, or the copy it had, its own or
// the shared one, when setup could not write there and kept it.
func (e Env) location(a Agent, state State) string {
	path := e.destination(a, state.Agents)
	if state.has(path) {
		return path
	}
	if own := filepath.Join(e.Folder(a), "ai-specs", "SKILL.md"); state.has(own) {
		return own
	}
	if served := e.destination(a, []string{a.ID, shared}); state.has(served) {
		return served
	}
	return path
}

// State is <AI_SPECS_HOME>/setup.json.
type State struct {
	Agents []string `json:"agents"`
	Copies []Copy   `json:"copies"`
}

func (s State) has(path string) bool {
	return slices.ContainsFunc(s.Copies, func(c Copy) bool { return c.Path == path })
}

// Copy is one file setup wrote.
type Copy struct {
	Path    string `json:"path"`
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
}

// StatePath is where the choice is recorded.
func StatePath(aiHome string) string { return filepath.Join(aiHome, "setup.json") }

// Load reads the recorded choice; found is false when setup never ran.
func Load(e Env) (state State, found bool, err error) {
	path := StatePath(e.AIHome)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return State{}, false, nil
	}
	if err == nil {
		err = json.Unmarshal(data, &state)
	}
	if err == nil && slices.ContainsFunc(state.Copies, func(c Copy) bool {
		return !filepath.IsAbs(c.Path) || filepath.Base(c.Path) != "SKILL.md" || c.SHA256 == ""
	}) {
		err = errors.New("a copy has no usable path or sha256")
	}
	if err != nil {
		return State{}, false, fmt.Errorf("%s is damaged (%v). Nothing was changed; fix or delete the file and run 'ai-specs setup' again", path, err)
	}
	return state, true, nil
}

// Answered reports whether setup already has an answer. A damaged record counts as
// one: only setup itself explains how to repair it.
func Answered(aiHome string) bool {
	_, err := os.Lstat(StatePath(aiHome))
	return !errors.Is(err, fs.ErrNotExist)
}

// Decline records that the user wants no agent, unless there is an answer already.
func Decline(e Env) error {
	if Answered(e.AIHome) {
		return nil
	}
	return save(e, State{})
}

func save(e Env, state State) error {
	if state.Agents == nil {
		state.Agents = []string{}
	}
	if state.Copies == nil {
		state.Copies = []Copy{}
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(StatePath(e.AIHome), append(data, '\n'))
}

func writeAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if err = errors.Join(err, tmp.Chmod(0o644), tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

type diskState int

const (
	noFolder diskState = iota
	noFile             // the folder is there without a SKILL.md
	regular
	other // a link, or something that is not a plain file in a plain folder
)

// inspect looks at a skill file without following links: setup never writes through one.
func inspect(path string) (diskState, string) {
	fi, err := os.Lstat(filepath.Dir(path))
	if errors.Is(err, fs.ErrNotExist) {
		return noFolder, ""
	}
	if err != nil || !fi.IsDir() {
		return other, ""
	}
	fi, err = os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return noFile, ""
	}
	if err != nil || !fi.Mode().IsRegular() {
		return other, ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return other, ""
	}
	return regular, digest(data)
}

// ErrBlocked means some destination was not ours, so the skill is not there.
var ErrBlocked = errors.New("some skill folders were left as they are")

type run struct {
	env            Env
	stdout, stderr io.Writer
	current        string // sha256 of this version's skill
	failed         error
}

func newRun(e Env, stdout, stderr io.Writer) *run {
	return &run{env: e, stdout: stdout, stderr: stderr, current: digest(e.Skill)}
}

func (r *run) warn(format string, args ...any) {
	fmt.Fprintf(r.stderr, "Warning: "+format+"\n", args...)
}

// place writes or renews the copy at path and returns its record. old is the
// record setup made for that path before, if any.
func (r *run) place(path string, old *Copy) *Copy {
	disk, sum := inspect(path)
	record := &Copy{Path: path, Version: r.env.Version, SHA256: r.current}
	switch {
	case disk == regular && sum == r.current:
		return record
	case disk == regular && old != nil && sum != old.SHA256:
		r.warn("%s was edited by hand; left as it is.", path)
		return old
	case disk == other || (disk == regular || disk == noFile) && old == nil:
		r.warn("%s was not created by ai-specs; left as it is. Move it away and run 'ai-specs setup' again.", filepath.Dir(path))
		r.failed = ErrBlocked
		return old
	}
	if err := writeAtomic(path, r.env.Skill); err != nil {
		if disk == noFolder {
			_ = os.Remove(filepath.Dir(path))
		}
		r.warn("could not write %s: %v", path, err)
		r.failed = ErrBlocked
		return old
	}
	verb := "Installed"
	if old != nil {
		verb = "Updated"
	}
	fmt.Fprintf(r.stdout, "%s %s\n", verb, path)
	return record
}

// drop forgets a copy, deleting it only when it is still what setup wrote.
func (r *run) drop(c Copy) {
	disk, sum := inspect(c.Path)
	switch {
	case disk == noFolder || disk == noFile:
	case disk == regular && (sum == c.SHA256 || sum == r.current):
		if err := os.Remove(c.Path); err != nil {
			r.warn("could not remove %s: %v", c.Path, err)
			return
		}
		_ = os.Remove(filepath.Dir(c.Path)) // only when empty
		fmt.Fprintf(r.stdout, "Removed %s\n", c.Path)
	default:
		r.warn("%s was changed by hand; left in place and no longer managed.", c.Path)
	}
}

// Apply makes chosen the exact set of agents with the skill.
func Apply(e Env, chosen []string, stdout, stderr io.Writer) error {
	state, _, err := Load(e)
	if err != nil {
		return err
	}
	recorded := map[string]Copy{}
	for _, c := range state.Copies {
		recorded[c.Path] = c
	}
	r := newRun(e, stdout, stderr)
	next := State{}
	var wanted []string
	for _, a := range agents {
		if !slices.Contains(chosen, a.ID) {
			continue
		}
		next.Agents = append(next.Agents, a.ID)
		if path := e.destination(a, chosen); !slices.Contains(wanted, path) {
			wanted = append(wanted, path)
		}
	}
	for _, path := range wanted {
		var old *Copy
		if c, ok := recorded[path]; ok {
			old = &c
		}
		if c := r.place(path, old); c != nil {
			next.Copies = append(next.Copies, *c)
		}
	}
	for _, c := range state.Copies {
		switch {
		case slices.Contains(wanted, c.Path):
		case slices.ContainsFunc(wanted, func(path string) bool { return sameFile(path, c.Path) }):
			// A link joins both folders: the file is still in use under the other path.
		case r.stillNeeded(c, state, next):
			next.Copies = append(next.Copies, c)
		default:
			r.drop(c)
		}
	}
	if err := save(e, next); err != nil {
		return err
	}
	r.noteOtherReaders(next)
	return r.failed
}

// stillNeeded reports whether c may be all that a chosen agent has, because some new
// destination did not get the skill.
func (r *run) stillNeeded(c Copy, before, next State) bool {
	if r.failed == nil {
		return false
	}
	known := false
	for _, a := range agents {
		if !slices.Contains(before.Agents, a.ID) || r.env.location(a, before) != c.Path {
			continue
		}
		known = true
		if slices.Contains(next.Agents, a.ID) && !next.has(r.env.destination(a, next.Agents)) {
			return true
		}
	}
	return !known // a variable moved the folders, so nobody can tell whose it was
}

func sameFile(a, b string) bool {
	fa, errA := os.Stat(a)
	fb, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(fa, fb)
}

// Refresh renews the recorded copies that nobody edited. It does nothing when
// setup never ran.
func Refresh(e Env, stdout, stderr io.Writer) error {
	state, found, err := Load(e)
	if err != nil || !found {
		return err
	}
	r := newRun(e, stdout, stderr)
	next := State{Agents: state.Agents}
	for _, c := range state.Copies {
		next.Copies = append(next.Copies, *r.place(c.Path, &c))
	}
	if !slices.Equal(next.Copies, state.Copies) {
		if err := save(e, next); err != nil {
			return err
		}
	}
	return r.failed
}

// noteOtherReaders says which agents that were not chosen see a copy anyway.
func (r *run) noteOtherReaders(state State) {
	for _, owner := range agents {
		folder := r.env.Folder(owner)
		if !slices.ContainsFunc(state.Copies, func(c Copy) bool { return c.Path == filepath.Join(folder, "ai-specs", "SKILL.md") }) {
			continue
		}
		var readers []string
		for _, a := range agents {
			if slices.Contains(a.Reads, owner.ID) && !slices.Contains(state.Agents, a.ID) {
				readers = append(readers, a.ID)
			}
		}
		if len(readers) > 0 {
			fmt.Fprintf(r.stdout, "Note: %s is also read by %s, so they see the skill too.\n", folder, strings.Join(readers, ", "))
		}
	}
}

// Use is how one agent that has the skill starts it.
type Use struct {
	Agent string
	Text  string
}

// Installed lists the chosen agents that currently have the skill.
func Installed(e Env) ([]Use, error) {
	state, _, err := Load(e)
	if err != nil {
		return nil, err
	}
	var uses []Use
	for _, a := range agents {
		if !slices.Contains(state.Agents, a.ID) {
			continue
		}
		path := e.location(a, state)
		if disk, _ := inspect(path); disk == regular && state.has(path) {
			uses = append(uses, Use{a.ID, a.Invoke})
		}
	}
	return uses, nil
}

// Status is one row of `setup --list`.
type Status struct {
	Agent              string
	Selected, Detected bool
	Path               string
	State              string // current, outdated, edited, missing or not ours
}

// List reports every supported agent.
func List(e Env) ([]Status, error) {
	state, _, err := Load(e)
	if err != nil {
		return nil, err
	}
	current := digest(e.Skill)
	var rows []Status
	for _, a := range agents {
		row := Status{Agent: a.ID, Selected: slices.Contains(state.Agents, a.ID), Detected: e.Detected(a),
			Path: e.location(a, state), State: "not ours"}
		i := slices.IndexFunc(state.Copies, func(c Copy) bool { return c.Path == row.Path })
		switch disk, sum := inspect(row.Path); {
		case disk == noFolder || disk == noFile:
			row.State = "missing"
		case disk == regular && sum == current:
			row.State = "current"
		case i >= 0 && disk == regular && sum == state.Copies[i].SHA256:
			row.State = "outdated"
		case i >= 0:
			row.State = "edited"
		}
		rows = append(rows, row)
	}
	return rows, nil
}
