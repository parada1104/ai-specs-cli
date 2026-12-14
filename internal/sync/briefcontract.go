package sync

import (
	"fmt"
	"os"
	"strings"

	"ai-specs.dev/ai-specs/internal/toml"
)

// BriefKind is the declared value type of one manifest [brief] key.
type BriefKind int

const (
	BriefText  BriefKind = iota // a string (intro, purpose)
	BriefBool                   // a boolean (render)
	BriefList                   // a list section; also accepts <name>_mode
	BriefTable                  // a key → description table (mcp_descriptions)
)

// BriefKey is one entry of the [brief] contract.
type BriefKey struct {
	Name string
	Kind BriefKind
}

// BriefContract is the typed contract of the manifest [brief] table, in render
// order. Every key the renderer reads is declared here; anything else is
// reported by ValidateBriefKeys instead of being ignored in silence.
var BriefContract = []BriefKey{
	{"intro", BriefText},
	{"purpose", BriefText},
	{"render", BriefBool},
	{"runtime_flow", BriefList},
	{"context_sources", BriefList},
	{"conflict_policy", BriefList},
	{"workflow_rules", BriefList},
	{"useful_commands", BriefList},
	{"mcp_descriptions", BriefTable},
}

func briefContractKey(name string) (BriefKey, bool) {
	for _, k := range BriefContract {
		if k.Name == name {
			return k, true
		}
	}
	return BriefKey{}, false
}

func briefContractNames(sectionsOnly bool) string {
	var names []string
	for _, k := range BriefContract {
		if !sectionsOnly || k.Kind == BriefList || k.Kind == BriefTable {
			names = append(names, k.Name)
		}
	}
	if !sectionsOnly {
		names = append(names, "<section>_mode")
	}
	return strings.Join(names, ", ")
}

// ValidateBriefKeys checks a manifest [brief] table against BriefContract and
// returns one diagnostic per unknown or mistyped key, in document order. The
// diagnostics are warnings: the renderer still ignores those keys. render and
// <section>_mode values keep their own diagnostics (ValidateBriefRender,
// ValidateBriefModes) and are not repeated here.
func ValidateBriefKeys(brief *toml.Table) []string {
	if brief == nil {
		return nil
	}
	var out []string
	for _, name := range brief.Keys() {
		val, _ := brief.Get(name)
		key, known := briefContractKey(name)
		if !known {
			if section, isMode := strings.CutSuffix(name, "_mode"); isMode {
				if k, ok := briefContractKey(section); ok && k.Kind == BriefList {
					continue
				}
			}
			switch val.(type) {
			case []any, *toml.Table:
				out = append(out, fmt.Sprintf("[brief].%s: custom brief sections are not supported (ignored); valid sections: %s", name, briefContractNames(true)))
			default:
				out = append(out, fmt.Sprintf("[brief].%s: unknown key (ignored); valid keys: %s", name, briefContractNames(false)))
			}
			continue
		}
		switch key.Kind {
		case BriefText:
			if _, ok := val.(string); !ok {
				out = append(out, fmt.Sprintf("[brief].%s must be a string; got %s", name, pyTypeName(val)))
			}
		case BriefList:
			if _, ok := val.([]any); !ok {
				out = append(out, fmt.Sprintf("[brief].%s must be a list; got %s (ignored)", name, pyTypeName(val)))
			}
		case BriefTable:
			if _, ok := val.(*toml.Table); !ok {
				out = append(out, fmt.Sprintf("[brief].%s must be a table; got %s (ignored)", name, pyTypeName(val)))
			}
		}
	}
	return out
}

// BriefKeyDiagnostics reads the manifest at tomlPath and returns
// ValidateBriefKeys for its [brief] table; an unreadable manifest yields none
// (the render path reports it).
func BriefKeyDiagnostics(tomlPath string) []string {
	data, err := os.ReadFile(tomlPath)
	if err != nil {
		return nil
	}
	root, err := toml.Parse(data)
	if err != nil {
		return nil
	}
	brief, _ := root.Table("brief")
	return ValidateBriefKeys(brief)
}
