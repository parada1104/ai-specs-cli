// Package testcmd resolves the project's declared test commands from the
// manifest's [project] table: test_command for the repository root and
// test_commands for declared subrepos. Each value is a string or an array of
// strings, so a polyglot repository can declare one command per toolchain.
package testcmd

import (
	"fmt"
	"strings"

	"ai-specs.dev/ai-specs/internal/config"
	"ai-specs.dev/ai-specs/internal/project"
	"ai-specs.dev/ai-specs/internal/toml"
)

// projectSection is the manifest table that declares the commands.
const projectSection = "project"

// RootScope is the Scope of a command that runs at the repository root.
const RootScope = "."

// Command is one declared test command and the directory it runs in, relative
// to the repository root (RootScope or a declared subrepo path).
type Command struct {
	Scope string `json:"scope"`
	Cmd   string `json:"cmd"`
}

// Declared reports whether the manifest declares any test command key, valid
// or not, so callers can tell "nothing declared" from "declared but invalid".
func Declared(manifest *toml.Table) bool {
	project, ok := manifest.Table(projectSection)
	if !ok {
		return false
	}
	_, root := project.Get("test_command")
	_, subrepos := project.Get("test_commands")
	return root || subrepos
}

// Resolve returns the root commands first, then each subrepo's commands in
// [project].subrepos order. An empty result with a nil error means nothing is
// declared.
func Resolve(manifest *toml.Table) ([]Command, error) {
	project, ok := manifest.Table(projectSection)
	if !ok {
		return nil, nil
	}
	var out []Command
	if value, ok := project.Get("test_command"); ok {
		cmds, err := commands(value, "[project].test_command")
		if err != nil {
			return nil, err
		}
		for _, cmd := range cmds {
			out = append(out, Command{Scope: RootScope, Cmd: cmd})
		}
	}
	value, ok := project.Get("test_commands")
	if !ok {
		return out, nil
	}
	table, ok := value.(*toml.Table)
	if !ok {
		return nil, fmt.Errorf("[project].test_commands must be a table")
	}
	declared := map[string]bool{}
	var order []string
	if items, ok := project.Array("subrepos"); ok {
		for _, item := range items {
			if s, isString := item.(string); isString && strings.TrimSpace(s) != "" {
				declared[strings.TrimSpace(s)] = true
				order = append(order, strings.TrimSpace(s))
			}
		}
	}
	for _, key := range table.Keys() {
		if !declared[key] {
			return nil, fmt.Errorf("[project].test_commands.%s is not a declared subrepo", key)
		}
	}
	for _, scope := range order {
		value, ok := table.Get(scope)
		if !ok {
			continue
		}
		cmds, err := commands(value, "[project].test_commands."+scope)
		if err != nil {
			return nil, err
		}
		for _, cmd := range cmds {
			out = append(out, Command{Scope: scope, Cmd: cmd})
		}
	}
	return out, nil
}

// ResolveAt resolves the commands of the manifest that governs root.
func ResolveAt(root string) ([]Command, error) {
	manifest, err := config.LoadManifest(project.ManifestPathFor(root))
	if err != nil {
		return nil, err
	}
	return Resolve(manifest)
}

func commands(value any, key string) ([]string, error) {
	var raw []any
	switch v := value.(type) {
	case string:
		raw = []any{v}
	case []any:
		raw = v
	default:
		return nil, fmt.Errorf("%s must be a string or an array of strings", key)
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		s, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("%s must be a string or an array of strings", key)
		}
		if strings.TrimSpace(s) == "" {
			return nil, fmt.Errorf("%s must not be empty", key)
		}
		out = append(out, strings.TrimSpace(s))
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s must not be empty", key)
	}
	return out, nil
}
