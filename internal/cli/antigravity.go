package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

type antigravityDecision struct {
	Decision string `json:"decision"`
	Reason   string `json:"reason,omitempty"`
}

// writeAntigravityDecision emits a strict Antigravity protojson hook decision
// (only "decision" and optional "reason" keys) on stdout and returns exit 0.
func writeAntigravityDecision(stdout io.Writer, decision, reason string) int {
	b, _ := json.Marshal(antigravityDecision{
		Decision: decision,
		Reason:   strings.TrimSpace(reason),
	})
	fmt.Fprintln(stdout, string(b))
	return 0
}

// extractHookFormat pulls --format <val> / --format=<val> from args,
// validating supported values ("" or "antigravity").
func extractHookFormat(args []string) (string, []string, error) {
	format := ""
	rest := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--format":
			if i+1 >= len(args) {
				return "", nil, fmt.Errorf("--format requires a value (supported: antigravity)")
			}
			i++
			format = args[i]
		case strings.HasPrefix(arg, "--format="):
			format = strings.TrimPrefix(arg, "--format=")
		default:
			rest = append(rest, arg)
			continue
		}
		if format != "antigravity" {
			return "", nil, fmt.Errorf("unknown --format '%s' (supported: antigravity)", format)
		}
	}
	return format, rest, nil
}

// eventCwdHint extracts the workspace directory from an Antigravity or legacy
// hook payload: cwd first, then workspacePaths[0].
func eventCwdHint(raw []byte) string {
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		return ""
	}
	if cwd, ok := obj["cwd"].(string); ok {
		if trimmed := strings.TrimSpace(cwd); trimmed != "" {
			return trimmed
		}
	}
	if ws, ok := obj["workspacePaths"].([]any); ok && len(ws) > 0 {
		if first, ok := ws[0].(string); ok {
			if trimmed := strings.TrimSpace(first); trimmed != "" {
				return trimmed
			}
		}
	}
	return ""
}
