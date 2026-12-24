package sync

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"ai-specs.dev/ai-specs/internal/lock"
)

// Adopting an AGENTS.md hands it to the generator, and the next sync replaces it.
// So adoption is refused while the file says something the generated brief does not:
// no sync may delete hand-written instructions.

var (
	briefListMarker   = regexp.MustCompile(`^(?:>\s*|[-*+]\s+(?:\[[ xX]\]\s+)?|\d+[.)]\s+)+`)
	briefBoldLabel    = regexp.MustCompile(`^\*\*[^*]+\*\*:?\s*`)
	briefFence        = regexp.MustCompile("^(?:(`{3,})[^`]*|(~{3,}).*)$")
	briefIndentedCode = regexp.MustCompile("^(?: {4}| {0,3}\t)")
	briefHeading      = regexp.MustCompile(`^#{1,6}(?:\s+(.*?))??(?:\s+#+)?\s*$`)
	briefStructure    = regexp.MustCompile("^(?:[-*_=]{3,}|\\|?[\\s:|-]+\\|?)$")
	briefTitle        = regexp.MustCompile(`^# .+ Runtime Brief$`)
)

// briefMinContained is the shortest line accepted as present because the generated
// text contains it (a rewrapped paragraph): a shorter one must match a whole line.
const briefMinContained = 20

func briefPlainLine(line string) string {
	line = briefListMarker.ReplaceAllString(strings.TrimSpace(line), "")
	return strings.Join(strings.Fields(line), " ")
}

// briefUnplacedLines returns the lines of disk that the generated brief does not have.
// Rules, fences, table borders and a title that only names the project or the file carry no
// instruction and are left out; any other heading counts by its text, because it can be a
// rule. Inside a code block or an HTML comment every line counts: there a # is no heading.
func briefUnplacedLines(disk, generated []byte) []string {
	known := map[string]bool{}
	var plain []string
	for _, line := range strings.Split(string(generated), "\n") {
		p := briefPlainLine(line)
		if m := briefHeading.FindStringSubmatch(p); m != nil {
			known[briefPlainLine(m[1])] = true
		}
		if p == "" {
			continue
		}
		plain = append(plain, p)
		known[p] = true
		known[briefBoldLabel.ReplaceAllString(p, "")] = true
	}
	text := strings.Join(plain, " ")
	generatedTitle, _, _ := strings.Cut(strings.ToLower(string(generated)), "\n")

	var out []string
	fence := "" // the marker that opened the current code block
	comment := false
	first := true // until the first line with text, which may be a title
	for _, line := range strings.Split(strings.TrimPrefix(string(disk), "\ufeff"), "\n") {
		trimmed := strings.TrimSpace(line)
		p := briefPlainLine(line)
		if m := briefFence.FindStringSubmatch(p); m != nil && !comment {
			marker := m[1] + m[2]
			if fence == "" {
				fence = marker
				continue
			}
			if marker == p && strings.HasPrefix(marker, fence) {
				fence = ""
				continue
			}
		}
		literal := fence != "" || comment || briefIndentedCode.MatchString(line)
		if fence == "" {
			if open, end := strings.LastIndex(line, "<!--"), strings.LastIndex(line, "-->"); open >= 0 || end >= 0 {
				comment = open > end
			}
		}
		title := first && strings.HasPrefix(trimmed, "# ")
		first = first && trimmed == ""
		if m := briefHeading.FindStringSubmatch(trimmed); m != nil && !literal {
			p = briefPlainLine(m[1])
			if name := strings.ToLower(p); title && (name == "agents.md" || name == "claude.md" || containsPhrase(generatedTitle, name)) {
				continue
			}
		}
		if trimmed == "" || !literal && (p == "" || briefStructure.MatchString(trimmed)) || known[p] {
			continue
		}
		if utf8.RuneCountInString(p) >= briefMinContained && containsPhrase(text, p) {
			continue
		}
		out = append(out, trimmed)
	}
	return out
}

// containsPhrase is strings.Contains that does not match inside a word.
func containsPhrase(text, phrase string) bool {
	for from := 0; ; {
		i := strings.Index(text[from:], phrase)
		if i < 0 {
			return false
		}
		start, end := from+i, from+i+len(phrase)
		before, _ := utf8.DecodeLastRuneInString(text[:start])
		after, _ := utf8.DecodeRuneInString(text[end:])
		if (start == 0 || !isWordRune(before)) && (end == len(text) || !isWordRune(after)) {
			return true
		}
		from = start + 1
	}
}

func isWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

// briefHandWritten reports a file that was not generated and still says something the
// generated brief does not. Versions up to 1.0.1 adopted such files, so a matching
// baseline is not proof that sync may replace them.
func briefHandWritten(disk, generated []byte) bool {
	title, _, _ := strings.Cut(strings.TrimLeft(string(disk), "\ufeff \t\r\n"), "\n")
	title = strings.TrimSpace(title)
	if briefTitle.MatchString(title) || title == "# AGENTS.md - Runtime context" {
		return false
	}
	return len(briefUnplacedLines(disk, generated)) > 0
}

const briefListLimit = 20

func writeBriefLines(w io.Writer, lines []string, limit int) {
	for i, line := range lines {
		if limit > 0 && i == limit {
			fmt.Fprintf(w, "      ... and %d more: ai-specs brief check\n", len(lines)-limit)
			return
		}
		fmt.Fprintf(w, "      %s\n", line)
	}
}

func writeAdoptRefusal(w io.Writer, path string, lines []string) {
	fmt.Fprintf(w, "  ✗ %s was not adopted: the next sync would delete %s that only it has\n", path, countLines(len(lines)))
	writeBriefLines(w, lines, briefListLimit)
	fmt.Fprint(w, "    move each one to [brief] in ai-specs/ai-specs.toml or to a skill, or delete it from the file;\n"+
		"    then the user runs ai-specs sync --adopt-brief again (an agent must not)\n")
}

func countLines(n int) string {
	if n == 1 {
		return "1 line"
	}
	return fmt.Sprintf("%d lines", n)
}

// adoptPreflight refuses `sync --adopt-brief` before the first write when one of the
// targets has lines the generated brief lacks. A view it cannot build is left to the
// render step, which applies the same rule.
func adoptPreflight(root, home string, targets []string, stderr io.Writer) int {
	view, err := BuildBriefView(BriefViewRequest{ProjectRoot: root, AISpecsHome: home})
	if err != nil {
		return 0
	}
	tomlPath := materializeManifestPath(root)
	if enabled, err := EvaluateBriefRender(tomlPath); err != nil || !enabled {
		return 0
	}
	rc := 0
	for _, path := range targets {
		agents := filepath.Join(path, "AGENTS.md")
		if lines := adoptionLoses(tomlPath, agents, view.WouldWrite, nil); len(lines) > 0 {
			writeAdoptRefusal(stderr, agents, lines)
			rc = 1
		}
	}
	return rc
}

// adoptionLoses returns the lines an adoption of outputPath would lose; none when the
// file is not up for adoption.
func adoptionLoses(tomlPath, outputPath string, content []byte, lk *lock.Lock) []string {
	switch briefEffectiveState(tomlPath, outputPath, content, briefLockPath(tomlPath), lk) {
	case "untracked", "user_modified":
	default:
		return nil
	}
	disk, err := os.ReadFile(outputPath)
	if err != nil {
		return nil
	}
	return briefUnplacedLines(disk, content)
}

// CheckBrief prints, for the root and each declared subrepo, who maintains AGENTS.md
// and which lines are only there. It writes nothing. Exit status 1 means that adopting
// would lose lines, 2 that the check could not run.
func CheckBrief(root, home string, stdout, stderr io.Writer) int {
	tomlPath := materializeManifestPath(root)
	if _, err := os.Stat(tomlPath); err != nil {
		fmt.Fprintf(stderr, "ERROR: %s not found; run 'ai-specs init' first\n", tomlPath)
		return 2
	}
	if enabled, err := EvaluateBriefRender(tomlPath); err == nil && !enabled {
		fmt.Fprintln(stdout, "AGENTS.md: yours ([brief].render = false); sync never writes it")
		return 0
	}
	view, err := BuildBriefView(BriefViewRequest{ProjectRoot: root, AISpecsHome: home})
	if err != nil {
		fmt.Fprintf(stderr, "ERROR: cannot generate the brief: %v\n", err)
		return 2
	}
	r := &runner{home: home, stdout: stdout, stderr: stderr, env: childEnv(home)}
	targets, ok := r.targetPaths(root)
	if !ok {
		return 2
	}
	rc := 0
	for _, path := range targets {
		agents := filepath.Join(path, "AGENTS.md")
		name, err := filepath.Rel(root, agents)
		if err != nil {
			name = agents
		}
		state := briefEffectiveState(tomlPath, agents, view.WouldWrite, briefLockPath(tomlPath), nil)
		switch state {
		case "missing":
			fmt.Fprintf(stdout, "%s: missing; sync will create it (%d bytes)\n", name, len(view.WouldWrite))
		case "managed_current", "managed_stale":
			fmt.Fprintf(stdout, "%s: maintained by ai-specs (%s)\n", name, state)
		case "marker":
			fmt.Fprintf(stdout, "%s: yours (it has the runtime-brief marker); sync never writes it\n", name)
		case "untracked", "user_modified":
			lines := adoptionLoses(tomlPath, agents, view.WouldWrite, nil)
			if len(lines) == 0 {
				fmt.Fprintf(stdout, "%s: hand-written (%s); every line is already in the generated brief\n", name, state)
				continue
			}
			rc = 1
			fmt.Fprintf(stdout, "%s: hand-written (%s); %s that only it has:\n", name, state, countLines(len(lines)))
			writeBriefLines(stdout, lines, 0)
		default:
			fmt.Fprintf(stdout, "%s: %s; sync leaves it alone\n", name, state)
		}
	}
	return rc
}
