package runner

import (
	"path/filepath"
	"regexp"
	"strings"
)

// pass2 (interpreter writers). The reference Bash gate
// (worktree-gate-legacy.sh) uses regex backreferences (\1, \3) to require a
// closing quote to match its opener. Go's RE2 has no backreferences, so each
// family matches with independent delimiter groups and pairing is enforced in
// Go (design decision D10): a mismatched pair must not yield a candidate.
var (
	pyOpenPattern    = regexp.MustCompile(`open\(\s*(["'])(.+?)(["'])\s*,\s*(["'])([^"']*)(["'])`)
	pyPathPattern    = regexp.MustCompile(`Path\(\s*(["'])(.+?)(["'])\s*\)\s*\.write_(?:text|bytes)\(`)
	nodeWritePattern = regexp.MustCompile(`(?:fs\.)?(?:writeFileSync|appendFileSync|writeFile|appendFile|createWriteStream)\(\s*(["'])(.+?)(["'])`)
	rubyWritePattern = regexp.MustCompile(`File\.write\(\s*(["'])(.+?)(["'])`)
	rubyOpenPattern  = regexp.MustCompile(`File\.open\(\s*(["'])(.+?)(["'])\s*,\s*(["'])([^"']*)(["'])`)
)

// init registers the pass2 patterns with --selftest (gateRegexps in main.go)
// so a pattern that fails to compile under the release toolchain is caught
// before the binary is trusted.
func init() {
	for _, p := range []*regexp.Regexp{pyOpenPattern, pyPathPattern, nodeWritePattern, rubyWritePattern, rubyOpenPattern} {
		gateRegexps = append(gateRegexps, p.String())
	}
}

// extractPass2 finds candidate write targets inside interpreter snippets:
// Python open(path, mode) and Path(path).write_text/write_bytes, the Node fs
// writers (writeFileSync, appendFileSync, writeFile, appendFile,
// createWriteStream) and Ruby File.write / File.open(path, mode). It mirrors
// the reference pass2(): the mode families require the mode to contain 'w',
// 'a' or 'x', and every closing delimiter must pair with its opener.
func extractPass2(cmd string) []string {
	var out []string
	for _, m := range pyOpenPattern.FindAllStringSubmatch(cmd, -1) {
		if m[1] != m[3] || m[4] != m[6] {
			continue
		}
		if strings.ContainsAny(m[5], "wax") {
			out = append(out, m[2])
		}
	}
	for _, m := range pyPathPattern.FindAllStringSubmatch(cmd, -1) {
		if m[1] == m[3] {
			out = append(out, m[2])
		}
	}
	for _, m := range nodeWritePattern.FindAllStringSubmatch(cmd, -1) {
		if m[1] == m[3] {
			out = append(out, m[2])
		}
	}
	for _, m := range rubyWritePattern.FindAllStringSubmatch(cmd, -1) {
		if m[1] == m[3] {
			out = append(out, m[2])
		}
	}
	for _, m := range rubyOpenPattern.FindAllStringSubmatch(cmd, -1) {
		if m[1] != m[3] || m[4] != m[6] {
			continue
		}
		if strings.ContainsAny(m[5], "wax") {
			out = append(out, m[2])
		}
	}
	return out
}

func extractPass1(tokens []string) []string {
	rich := make([]token, len(tokens))
	for i, s := range tokens {
		var redirs, pipes []int
		for j := 0; j < len(s); j++ {
			if s[j] == '>' {
				redirs = append(redirs, j)
			} else if s[j] == '|' {
				pipes = append(pipes, j)
			}
		}
		rich[i] = token{
			text:              s,
			unquotedRedirects: redirs,
			unquotedPipes:     pipes,
		}
	}
	return extractPass1Tokens(rich)
}

func extractPass1Tokens(tokens []token) []string {
	out := extractRedirectsTokens(tokens)
	strs := make([]string, len(tokens))
	for i, tok := range tokens {
		strs[i] = tok.text
	}
	for i, t := range strs {
		if !commandPosition(tokens[:i]) && !(t == "mv" && isGitMvPrefix(tokens[:i])) {
			continue
		}
		if t == "tee" {
			for _, arg := range strs[i+1:] {
				if arg != "-a" && len(arg) > 0 && arg[0] != '-' {
					out = append(out, arg)
				}
			}
			break
		}
		if t == "sed" || t == "perl" {
			if hasI(t, strs[i+1:]) {
				args := nonFlags(strs[i+1:])
				if len(args) > 0 {
					out = append(out, args[len(args)-1])
				}
			}
			break
		}
		if t == "cp" || t == "mv" || t == "install" || t == "ln" {
			if dir, ok := targetDir(strs[i+1:]); ok {
				out = append(out, dir)
				break
			}
			args := nonFlags(strs[i+1:])
			if len(args) > 0 {
				out = append(out, args[len(args)-1])
			}
			break
		}
	}
	return dedupeStrings(out)
}

// isReadOnlySearchCommand reports whether a command segment invokes a
// read-only search tool (rg, grep, git grep, ag) so pass2 interpreter regexes
// do not fire on search patterns.
func isReadOnlySearchCommand(tokens []string) bool {
	i := 0
	for i < len(tokens) {
		p := tokens[i]
		if p != "sudo" && p != "env" && p != "command" && !strings.Contains(p, "=") {
			break
		}
		i++
	}
	if i >= len(tokens) {
		return false
	}
	cmd := filepath.Base(tokens[i])
	switch cmd {
	case "rg", "grep", "egrep", "fgrep", "ag":
		return true
	case "git":
		for j := i + 1; j < len(tokens); j++ {
			t := tokens[j]
			if t == "--" {
				return false
			}
			if t == "-C" || t == "-c" || t == "--git-dir" || t == "--work-tree" {
				j++
				continue
			}
			if strings.HasPrefix(t, "-") {
				continue
			}
			return t == "grep"
		}
	}
	return false
}

// commandPosition reports whether only wrappers (sudo, env, VAR=x ...) precede
// the command word since the last unquoted shell separator.
func commandPosition(prefix []token) bool {
	start := 0
	for i, p := range prefix {
		if !p.quoted && isShellSep(p.text) {
			start = i + 1
		}
	}
	for _, p := range prefix[start:] {
		if p.text != "sudo" && p.text != "env" && p.text != "command" && !strings.Contains(p.text, "=") {
			return false
		}
	}
	return true
}

// isGitMvPrefix reports whether prefix is [wrappers...] git [global-flags...]
// with no subcommand yet, so `git [-C dir] mv src dst` is recognized while
// `git log --grep mv` is not.
func isGitMvPrefix(prefix []token) bool {
	start := 0
	for i, p := range prefix {
		if !p.quoted && isShellSep(p.text) {
			start = i + 1
		}
	}
	i := start
	for i < len(prefix) {
		p := prefix[i].text
		if p != "sudo" && p != "env" && p != "command" && !strings.Contains(p, "=") {
			break
		}
		i++
	}
	if i >= len(prefix) || !isGitWord(prefix[i].text) {
		return false
	}
	for j := i + 1; j < len(prefix); j++ {
		t := prefix[j].text
		if t == "--" {
			return false
		}
		if t == "-C" || t == "-c" || t == "--git-dir" || t == "--work-tree" {
			j++
			if j >= len(prefix) {
				return false
			}
			continue
		}
		if strings.HasPrefix(t, "-") {
			continue
		}
		// Another non-flag subcommand already appeared before mv.
		return false
	}
	return true
}

// targetDir resolves -t DIR, -tDIR, a bundled -rt DIR and --target-directory
// [=]DIR; the last one wins. A short cluster stops at a flag that takes the
// rest of the cluster as its argument (install -m/-o/-g, -S suffix).
func targetDir(ts []string) (string, bool) {
	dir, found := "", false
	for i := 0; i < len(ts); i++ {
		t := ts[i]
		switch {
		case strings.HasPrefix(t, "--target-directory="):
			dir, found = strings.TrimPrefix(t, "--target-directory="), true
		case t == "--target-directory" && i+1 < len(ts):
			i++
			dir, found = ts[i], true
		case len(t) > 1 && t[0] == '-' && t[1] != '-':
			for j := 1; j < len(t); j++ {
				if t[j] == 't' {
					if j+1 < len(t) {
						dir, found = t[j+1:], true
					} else if i+1 < len(ts) {
						i++
						dir, found = ts[i], true
					}
					break
				}
				if strings.IndexByte("SmogBZ", t[j]) >= 0 {
					break
				}
			}
		}
	}
	return dir, found
}

// hasI reports whether a sed/perl argument list edits in place: --in-place
// (sed) or a short cluster carrying i (-i, -i.bak, -ni, -pi, -0777pi). The
// cluster stops at a flag that swallows the rest of the token as its argument
// (sed -e/-f/-l; perl -e/-E/-M/-m/-I/-F/-C/-x) so -Mstrict is not -i.
func hasI(tool string, ts []string) bool {
	stop := "efl"
	if tool == "perl" {
		stop = "eEMmIFCx"
	}
	for _, t := range ts {
		if tool == "sed" && strings.HasPrefix(t, "--in-place") {
			return true
		}
		if len(t) < 2 || t[0] != '-' || t[1] == '-' {
			continue
		}
		for j := 1; j < len(t); j++ {
			if t[j] == 'i' {
				return true
			}
			if strings.IndexByte(stop, t[j]) >= 0 {
				break
			}
		}
	}
	return false
}
func nonFlags(ts []string) []string {
	var out []string
	for _, t := range ts {
		if len(t) > 0 && t[0] != '-' {
			out = append(out, t)
		}
	}
	return out
}
func containsInt(xs []int, target int) bool {
	for _, x := range xs {
		if x == target {
			return true
		}
	}
	return false
}

func extractRedirectsTokens(tokens []token) []string {
	var out []string
	for i := 0; i < len(tokens); i++ {
		tok := tokens[i]
		redirs := tok.unquotedRedirects
		if len(redirs) == 0 {
			continue
		}
		t := tok.text
		consumedNext := false
		for r := 0; r < len(redirs); r++ {
			pos := redirs[r]
			opEnd := pos + 1
			if r+1 < len(redirs) && redirs[r+1] == pos+1 {
				opEnd = pos + 2
				r++
			} else if pos+1 < len(t) && t[pos+1] == '|' && containsInt(tok.unquotedPipes, pos+1) {
				opEnd = pos + 2
			}
			targetEnd := len(t)
			if r+1 < len(redirs) {
				targetEnd = redirs[r+1]
			}
			target := t[opEnd:targetEnd]
			if target != "" {
				if target[0] != '&' {
					out = append(out, target)
				}
				continue
			}
			if opEnd == len(t) && i+1 < len(tokens) {
				next := tokens[i+1]
				if len(next.unquotedRedirects) == 0 {
					if next.text != "" && next.text[0] != '&' {
						out = append(out, next.text)
					}
					consumedNext = true
				} else if next.unquotedRedirects[0] > 0 {
					nextTarget := next.text[:next.unquotedRedirects[0]]
					if nextTarget[0] != '&' {
						out = append(out, nextTarget)
					}
				}
			}
		}
		if consumedNext {
			i++
		}
	}
	return out
}

// scrub mirrors the reference dedupe() scrub step (worktree-gate-legacy.sh:90-100):
// a candidate that is empty or whitespace-only, the literal ".", "-", any
// "&"-prefixed token (fd duplication), or the /dev/null | /dev/stdout |
// /dev/stderr | /dev/fd/* special files is not a real write target and is
// dropped. Returns "" for scrubbed values so the dedupe loop discards them.
func scrub(path string) string {
	p := strings.TrimSpace(path)
	if p == "" || p == "." || p == "-" {
		return ""
	}
	if strings.HasPrefix(p, "&") {
		return ""
	}
	if p == "/dev/null" || p == "/dev/stdout" || p == "/dev/stderr" ||
		strings.HasPrefix(p, "/dev/fd/") {
		return ""
	}
	return p
}

// dedupeStrings mirrors the reference dedupe() (worktree-gate-legacy.sh:102-110):
// scrub every candidate first (dropping scrubbed values), then keep the first
// occurrence order.
func dedupeStrings(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		s = scrub(s)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}
