package migrate

// Markdown helpers for folding OpenSpec change files into an ODD plan and back.
// Every transform here has an inverse in the same file, so a round trip keeps
// the information: headings shift one level when a file becomes a plan
// section, and a file whose headings cannot shift is embedded verbatim in a
// fenced block instead.

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	headingRe = regexp.MustCompile(`^(#{1,6})([ \t].*)?$`)
	fenceRe   = regexp.MustCompile(`^[ ]{0,3}(` + "`{3,}" + `|~{3,})`)
	// titleCommentRe is the marker that keeps a file's own H1 inside a plan section.
	titleCommentRe = regexp.MustCompile(`^<!-- ai-specs migrate: source ([^ ]+) title: (.*) -->$`)
	// derivedMarker opens a plan section the migration derived from the deltas.
	derivedMarker = "<!-- ai-specs migrate: derived from the change deltas -->"
	// skeletonMarker tags a generated proposal.md/design.md skeleton.
	skeletonMarker = "<!-- ai-specs migrate: generated skeleton -->"
	verbatimInfo   = "markdown ai-specs:verbatim"
	noEOLInfo      = " ai-specs:no-final-newline"
)

// section is one level-2 part of a plan: Title is empty for the preamble.
type section struct {
	Title string
	Body  string // lines after the heading, newline-terminated
}

// splitLines splits keeping no terminators; a trailing newline yields no extra line.
// shortcut: CRLF is folded to LF, so a CRLF proposal/design embedded in a plan comes
// back with LF endings (text intact, backup keeps the bytes); keep \r if a CRLF repo needs it.
func splitLines(s string) []string {
	s = strings.TrimSuffix(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func joinLines(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}

// walkHeadings calls fn for every line with its heading level (0 when the line
// is not a heading or sits inside a fenced code block).
func walkHeadings(lines []string, fn func(i, level int)) {
	fence := ""
	for i, line := range lines {
		if m := fenceRe.FindStringSubmatch(line); m != nil {
			marker := m[1]
			switch {
			case fence == "":
				fence = marker
			case marker[0] == fence[0] && len(marker) >= len(fence) && strings.TrimSpace(line) == marker:
				fence = ""
			}
			fn(i, 0)
			continue
		}
		if fence == "" {
			if m := headingRe.FindStringSubmatch(line); m != nil {
				fn(i, len(m[1]))
				continue
			}
		}
		fn(i, 0)
	}
}

// splitSections splits a plan into its preamble and level-2 sections.
func splitSections(content string) []section {
	lines := splitLines(content)
	out := []section{{}}
	var body []string
	walkHeadings(lines, func(i, level int) {
		if level == 2 {
			out[len(out)-1].Body = joinLines(body)
			body = nil
			out = append(out, section{Title: strings.TrimSpace(lines[i][2:])})
			return
		}
		body = append(body, lines[i])
	})
	out[len(out)-1].Body = joinLines(body)
	return out
}

func joinSections(sections []section) string {
	var b strings.Builder
	for i, s := range sections {
		if s.Title != "" {
			if i > 0 && b.Len() > 0 && !strings.HasSuffix(b.String(), "\n\n") {
				b.WriteString("\n")
			}
			b.WriteString("## " + s.Title + "\n")
		}
		b.WriteString(s.Body)
	}
	return b.String()
}

func findSection(sections []section, title string) int {
	for i, s := range sections {
		if strings.EqualFold(s.Title, title) {
			return i
		}
	}
	return -1
}

// hasSection reports a level-2 heading outside code fences.
func hasSection(content, title string) bool {
	return findSection(splitSections(content), title) >= 0
}

// fence returns a tilde fence longer than any tilde run in content.
func fence(content string) string {
	longest := 0
	run := 0
	for _, r := range content {
		if r == '~' {
			run++
			if run > longest {
				longest = run
			}
		} else {
			run = 0
		}
	}
	if longest < 3 {
		longest = 3
	}
	return strings.Repeat("~", longest+1)
}

// embedVerbatim wraps content in a fence that restores it byte for byte.
func embedVerbatim(content, info string) string {
	f := fence(content)
	if !strings.HasSuffix(content, "\n") {
		return f + info + noEOLInfo + "\n" + content + "\n" + f + "\n"
	}
	return f + info + "\n" + content + f + "\n"
}

// unembed parses a fenced block that starts at lines[0]; it returns the content,
// the info string and the number of lines consumed.
func unembed(lines []string) (string, string, int, bool) {
	if len(lines) == 0 {
		return "", "", 0, false
	}
	open := lines[0]
	n := 0
	for n < len(open) && open[n] == '~' {
		n++
	}
	if n < 4 {
		return "", "", 0, false
	}
	f, info := open[:n], open[n:]
	for i := 1; i < len(lines); i++ {
		if lines[i] == f {
			content := joinLines(lines[1:i])
			if strings.HasSuffix(info, noEOLInfo) {
				info = strings.TrimSuffix(info, noEOLInfo)
				content = strings.TrimSuffix(content, "\n")
			}
			return content, info, i + 1, true
		}
	}
	return "", "", 0, false
}

// toSectionBody turns a whole file into the body of a plan section: its leading
// H1 becomes a title comment and every other heading shifts one level down. A
// file that cannot shift (another H1, or a level-6 heading) is embedded
// verbatim instead; the second result reports that fallback.
func toSectionBody(name, content string) (string, bool) {
	lines := splitLines(content)
	title := ""
	if len(lines) > 0 && strings.HasPrefix(lines[0], "# ") {
		title = lines[0]
		lines = lines[1:]
		for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
			lines = lines[1:]
		}
	}
	ok := true
	walkHeadings(lines, func(i, level int) {
		if level == 1 || level == 6 {
			ok = false
		}
	})
	if !ok {
		return "\n" + embedVerbatim(content, verbatimInfo) + "\n", true
	}
	walkHeadings(lines, func(i, level int) {
		if level > 0 {
			lines[i] = "#" + lines[i]
		}
	})
	var b strings.Builder
	b.WriteString("\n")
	if title != "" {
		b.WriteString("<!-- ai-specs migrate: source " + name + " title: " + title + " -->\n")
		if len(lines) > 0 {
			b.WriteString("\n")
		}
	}
	b.WriteString(joinLines(lines))
	b.WriteString("\n")
	return b.String(), false
}

// fromSectionBody inverts toSectionBody; fallbackTitle is the H1 used when the
// section carries no title comment (a section written natively in ODD).
func fromSectionBody(body, fallbackTitle string) string {
	lines := splitLines(body)
	for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	if content, info, used, ok := unembed(lines); ok && info == verbatimInfo && used == len(lines) {
		return content
	}
	title := fallbackTitle
	if len(lines) > 0 {
		if m := titleCommentRe.FindStringSubmatch(lines[0]); m != nil {
			title = m[2]
			lines = lines[1:]
			for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
				lines = lines[1:]
			}
		}
	}
	walkHeadings(lines, func(i, level int) {
		if level >= 3 {
			lines[i] = lines[i][1:]
		}
	})
	if len(lines) == 0 {
		return title + "\n"
	}
	return title + "\n\n" + joinLines(lines)
}

// requirementNames lists the `### Requirement:` names of a delta, in order.
func requirementNames(content string) []string {
	var names []string
	lines := splitLines(content)
	walkHeadings(lines, func(i, level int) {
		if level == 3 {
			if name, ok := strings.CutPrefix(strings.TrimSpace(lines[i][3:]), "Requirement:"); ok {
				names = append(names, strings.TrimSpace(name))
			}
		}
	})
	return names
}

// normalizeDelta rewrites the legacy bare `## Requirements` heading to the
// `## ADDED Requirements` operation the promoter reads; other lines are kept.
func normalizeDelta(content string) (string, bool) {
	lines := splitLines(content)
	changed := false
	walkHeadings(lines, func(i, level int) {
		if level == 2 && strings.TrimSpace(lines[i]) == "## Requirements" {
			lines[i] = "## ADDED Requirements"
			changed = true
		}
	})
	if !changed {
		return content, false
	}
	out := joinLines(lines)
	if !strings.HasSuffix(content, "\n") {
		out = strings.TrimSuffix(out, "\n")
	}
	return out, true
}

// taskCounts counts done and open checkboxes outside code fences.
func taskCounts(content string) (done, open int) {
	lines := splitLines(content)
	fenceOpen := false
	for _, line := range lines {
		if fenceRe.MatchString(line) {
			fenceOpen = !fenceOpen
			continue
		}
		if fenceOpen {
			continue
		}
		t := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(t, "- [x]"), strings.HasPrefix(t, "- [X]"), strings.HasPrefix(t, "* [x]"):
			done++
		case strings.HasPrefix(t, "- [ ]"), strings.HasPrefix(t, "* [ ]"):
			open++
		}
	}
	return done, open
}

// phase names the checkbox state of a plan; both layouts derive it the same way.
func phase(content string) string {
	done, open := taskCounts(content)
	switch {
	case done == 0 && open == 0:
		return "no checkboxes"
	case open == 0:
		return "all tasks done (" + itoa(done) + "/" + itoa(done) + ")"
	default:
		return "in progress (" + itoa(done) + "/" + itoa(done+open) + " done)"
	}
}

func itoa(n int) string { return strconv.Itoa(n) }
