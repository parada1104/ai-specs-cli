package engram

// Engram's installer rewrites files that belong to the user, and drops part of them.
// A Guard copies them first and puts back what was the user's.

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"ai-specs.dev/ai-specs/internal/toml"
)

// Guard holds one agent's files as they were before the installer ran.
type Guard struct {
	host   Host
	agent  Agent
	before map[string][]byte
	Backup string // directory with the copies
}

// Guard reads the files the agent's installer writes and copies the ones that exist
// to backup. The installer must not run when it fails.
func (h Host) Guard(a Agent, backup string) (*Guard, error) {
	g := &Guard{host: h, agent: a, before: map[string][]byte{}, Backup: backup}
	for _, path := range a.files(h) {
		text, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if filepath.Ext(path) == ".toml" {
			if _, err := toml.Parse(text); err != nil {
				return nil, fmt.Errorf("%s cannot be read, so your settings could not be kept: %w", path, err)
			}
		}
		// Configuration files can hold tokens.
		if err := os.MkdirAll(backup, 0o700); err != nil {
			return nil, err
		}
		if err := os.WriteFile(filepath.Join(backup, filepath.Base(path)), text, 0o600); err != nil {
			return nil, err
		}
		g.before[path] = text
	}
	return g, nil
}

// Restore puts back what the installer took from the user and names it in kept. A file
// it cannot put together again returns whole to what it was, with an error. Without
// changes in the user's files, the copies go away and Backup is empty.
func (g *Guard) Restore() (kept []string, err error) {
	changed := false
	var failed []error
	for _, path := range g.agent.files(g.host) {
		before, existed := g.before[path]
		if !existed {
			continue
		}
		after, err := os.ReadFile(path)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			failed = append(failed, err)
			continue
		}
		final, names, err := g.agent.keep(g.host, path, before, after)
		if err != nil {
			final = before
			failed = append(failed, fmt.Errorf("%s is as it was before, because %w", path, err))
		}
		if !bytes.Equal(final, after) {
			if err := os.WriteFile(path, final, 0o644); err != nil { // an existing file keeps its mode
				failed = append(failed, err)
				continue
			}
		}
		kept = append(kept, names...)
		changed = changed || !bytes.Equal(final, before)
	}
	if !changed && len(failed) == 0 {
		if g.Backup != "" {
			_ = os.RemoveAll(g.Backup)
		}
		g.Backup = ""
	}
	return kept, errors.Join(failed...)
}

// keepAll accepts the installer's version: it only adds to the file.
func keepAll(_ Host, _ string, _, after []byte) ([]byte, []string, error) { return after, nil, nil }

// keepOpenCode puts back an engram server the user had, whose command the installer
// replaces, and tui.json, which it rewrites without comments to add a status line.
func keepOpenCode(_ Host, path string, before, after []byte) ([]byte, []string, error) {
	if bytes.Equal(before, after) {
		return after, nil, nil
	}
	switch name := filepath.Base(path); {
	case strings.HasPrefix(name, "tui."):
		return before, []string{path + " (for Engram's sub-agent status line, add \"opencode-subagent-statusline\" to its \"plugin\" list)"}, nil
	case strings.HasPrefix(name, "opencode.") && openCodeServer(before):
		return before, []string{"the engram server in " + path}, nil
	}
	return after, nil, nil
}

// codexOverrides are the settings the installer removes, to repair the ones older
// versions of Engram pointed at these files of its own.
var codexOverrides = map[string]string{
	"model_instructions_file":          "engram-instructions.md",
	"experimental_compact_prompt_file": "engram-compact-prompt.md",
}

// keepCodex puts back in config.toml the overrides that are the user's and an engram
// server they already had, with their comments.
func keepCodex(h Host, path string, before, after []byte) ([]byte, []string, error) {
	if filepath.Base(path) != "config.toml" || bytes.Equal(before, after) {
		return after, nil, nil
	}
	old, err := toml.Parse(before)
	if err != nil {
		return nil, nil, err
	}
	now, err := toml.Parse(after)
	if err != nil {
		return nil, nil, fmt.Errorf("Engram left it unreadable: %w", err)
	}
	want := now.Any()
	var kept, theirs []string // theirs: Engram's own overrides, which stay out
	for _, key := range []string{"model_instructions_file", "experimental_compact_prompt_file"} {
		value, set := old.Get(key)
		if !set {
			continue
		}
		if file, ok := value.(string); ok && h.codexFile(file) == filepath.Join(h.codex(), codexOverrides[key]) {
			theirs = append(theirs, key)
			continue
		}
		want[key] = old.Any()[key]
		kept = append(kept, key)
	}
	oldParts, parts := tomlParts(before), tomlParts(after)
	if len(kept) > 0 {
		parts[0].text = inPlaceOf(parts[0].text, withoutKeys(oldParts[0].text, theirs))
	}
	isServer := func(p tomlPart) bool { return p.name == "mcp_servers\x00engram" }
	mine, at := slices.IndexFunc(oldParts, isServer), slices.IndexFunc(parts, isServer)
	if mine >= 0 && at >= 0 && strings.TrimSpace(oldParts[mine].text) != strings.TrimSpace(parts[at].text) {
		parts[at].text = inPlaceOf(parts[at].text, oldParts[mine].text)
		servers, _ := old.Any()["mcp_servers"].(map[string]any)
		if all, ok := want["mcp_servers"].(map[string]any); ok {
			all["engram"] = servers["engram"]
		}
		kept = append(kept, "[mcp_servers.engram]")
	}
	if len(kept) == 0 {
		return after, nil, nil
	}
	var text strings.Builder
	for i, part := range parts {
		text.WriteString(part.text)
		if i < len(parts)-1 && part.text != "" && !strings.HasSuffix(part.text, "\n") {
			text.WriteString("\n")
		}
	}
	final, err := toml.Parse([]byte(text.String()))
	if err != nil || !reflect.DeepEqual(final.Any(), want) {
		return nil, nil, fmt.Errorf("Engram's installer drops %s from it and it could not be put back. Move that out of the file, run ai-specs setup and add it again", strings.Join(kept, " and "))
	}
	for i := range kept {
		kept[i] += " in " + path
	}
	return []byte(text.String()), kept, nil
}

// inPlaceOf is text with the blank lines that end the part it replaces.
func inPlaceOf(part, text string) string {
	return strings.TrimRight(text, "\r\n") + part[len(strings.TrimRight(part, "\r\n")):]
}

// codexFile is the path Codex reads for a file named in its configuration.
func (h Host) codexFile(name string) string {
	if rest, ok := strings.CutPrefix(name, "~/"); ok {
		return filepath.Join(h.Home, rest)
	}
	if filepath.IsAbs(name) {
		return filepath.Clean(name)
	}
	return filepath.Join(h.codex(), name)
}

// tomlPart is a table with its header, comments included. The first one has no name:
// it is what comes before any table.
type tomlPart struct{ name, text string }

// tomlParts cuts by lines that read as a header. Such a line inside a string or an
// array would cut in the wrong place, so the caller parses what it puts together.
func tomlParts(text []byte) []tomlPart {
	parts := []tomlPart{{}}
	for _, line := range strings.SplitAfter(string(text), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "[") {
			if table, err := toml.Parse([]byte(line)); err == nil {
				parts = append(parts, tomlPart{name: strings.Join(tablePath(table), "\x00")})
			}
		}
		parts[len(parts)-1].text += line
	}
	return parts
}

// tablePath is the path of the only table of a document.
func tablePath(table *toml.Table) []string {
	var path []string
	for table != nil && len(table.Keys()) == 1 {
		key := table.Keys()[0]
		path = append(path, key)
		table, _ = table.Table(key)
	}
	return path
}

// withoutKeys takes out the lines that only set one of keys.
func withoutKeys(text string, keys []string) string {
	var out strings.Builder
	for _, line := range strings.SplitAfter(text, "\n") {
		if table, err := toml.Parse([]byte(line)); err == nil && len(table.Keys()) == 1 && slices.Contains(keys, table.Keys()[0]) {
			continue
		}
		out.WriteString(line)
	}
	return out.String()
}

// jsonc turns JSON with comments and trailing commas into JSON.
func jsonc(text []byte) []byte {
	out := make([]byte, 0, len(text))
	comma := -1 // position in out of a comma with nothing after it yet
	for i := 0; i < len(text); i++ {
		c := text[i]
		switch {
		case c == '"':
			start := i
			for i++; i < len(text) && text[i] != '"'; i++ {
				if text[i] == '\\' {
					i++
				}
			}
			out, comma = append(out, text[start:min(i+1, len(text))]...), -1
			continue
		case c == '/' && i+1 < len(text) && text[i+1] == '/':
			for i+1 < len(text) && text[i+1] != '\n' {
				i++
			}
			continue
		case c == '/' && i+1 < len(text) && text[i+1] == '*':
			end := bytes.Index(text[i+2:], []byte("*/"))
			if end < 0 {
				return out
			}
			i += end + 3
			continue
		case c == ',':
			comma = len(out)
		case (c == '}' || c == ']') && comma >= 0:
			out[comma], comma = ' ', -1
		case c != ' ' && c != '\t' && c != '\r' && c != '\n':
			comma = -1
		}
		out = append(out, c)
	}
	return out
}
