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

func richTokensFromStrings(tokens []string) []token {
	rich := make([]token, len(tokens))
	for i, s := range tokens {
		var redirs, less, pipes []int
		for j := 0; j < len(s); j++ {
			if s[j] == '>' {
				redirs = append(redirs, j)
			} else if s[j] == '<' {
				less = append(less, j)
			} else if s[j] == '|' {
				pipes = append(pipes, j)
			}
		}
		rich[i] = token{
			text:              s,
			unquotedRedirects: redirs,
			unquotedLess:      less,
			unquotedPipes:     pipes,
		}
	}
	return rich
}

func extractPass1(tokens []string) []string {
	return extractPass1Tokens(richTokensFromStrings(tokens))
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
		argStrs := commandArgStrings(tokens[i+1:])
		if t == "tee" {
			for _, arg := range argStrs {
				if arg != "-a" && len(arg) > 0 && arg[0] != '-' {
					out = append(out, arg)
				}
			}
			break
		}
		if t == "sed" || t == "perl" {
			if hasI(t, argStrs) {
				args := nonFlags(argStrs)
				if len(args) > 0 {
					out = append(out, args[len(args)-1])
				}
			}
			break
		}
		if t == "cp" || t == "mv" || t == "install" || t == "ln" {
			if dir, ok := targetDir(argStrs); ok {
				out = append(out, dir)
				break
			}
			args := nonFlags(argStrs)
			if len(args) > 0 {
				out = append(out, args[len(args)-1])
			}
			break
		}
	}
	return dedupeStrings(out)
}

func commandArgStrings(rest []token) []string {
	out := make([]string, 0, len(rest))
	for j := 0; j < len(rest); {
		tok := rest[j]
		if !tok.quoted && (tok.text == ")" || tok.text == "}") {
			break
		}
		if next, matched, ok := skipLeadingRedirection(rest, j); matched {
			if !ok {
				j++
			} else {
				j = next
			}
			continue
		}
		out = append(out, tok.text)
		j++
	}
	return out
}

// isReadOnlySearchCommand reports whether a command segment invokes a
// read-only search tool (rg, grep, git grep, ag) so pass2 interpreter regexes
// do not fire on search patterns.
func isReadOnlySearchCommand(tokens []string) bool {
	return isReadOnlySearchTokens(richTokensFromStrings(tokens))
}

func isReadOnlySearchTokens(tokens []token) bool {
	seg := afterLastShellSep(tokens)
	i, ok := skipCommandPrefixes(seg)
	if !ok || i >= len(seg) {
		return false
	}
	cmd := filepath.Base(seg[i].text)
	switch cmd {
	case "rg", "grep", "egrep", "fgrep", "ag":
		return true
	case "git":
		for j := i + 1; j < len(seg); j++ {
			t := seg[j].text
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

func afterLastShellSep(tokens []token) []token {
	start := 0
	for i, p := range tokens {
		if !p.quoted && isShellSep(p.text) {
			start = i + 1
		}
	}
	return tokens[start:]
}

func isUnquotedControlPrefix(tok token) bool {
	if tok.quoted {
		return false
	}
	switch tok.text {
	case "if", "then", "elif", "else", "do", "while", "until", "!", "{", "(", "coproc":
		return true
	}
	return false
}

func isEnvAssignment(s string) bool {
	eq := strings.IndexByte(s, '=')
	if eq <= 0 {
		return false
	}
	name := s[:eq]
	for i := 0; i < len(name); i++ {
		c := name[i]
		isLetter := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_'
		isDigit := c >= '0' && c <= '9'
		if i == 0 && !isLetter {
			return false
		}
		if !isLetter && !isDigit {
			return false
		}
	}
	return true
}

var sudoLongArgFlags = map[string]bool{
	"--user":            true,
	"--group":           true,
	"--chdir":           true,
	"--host":            true,
	"--prompt":          true,
	"--role":            true,
	"--type":            true,
	"--command-timeout": true,
	"--other-user":      true,
	"--close-from":      true,
}

var envLongArgFlags = map[string]bool{
	"--unset":        true,
	"--chdir":        true,
	"--split-string": true,
}

// skipWrapperOptions advances past a wrapper token and its option flags/args.
// Returns (nextIdx, true) or (0, false) if the token stream ends mid-option or
// uses a non-executing query flag (e.g. command -v).
func skipWrapperOptions(tokens []token, i int) (int, bool) {
	tok := tokens[i]
	base := filepath.Base(tok.text)
	j := i + 1
	switch base {
	case "sudo":
		for j < len(tokens) {
			t := tokens[j].text
			if t == "--" {
				return j + 1, true
			}
			if len(t) < 2 || t[0] != '-' {
				return j, true
			}
			if strings.HasPrefix(t, "--") {
				if !strings.Contains(t, "=") && sudoLongArgFlags[t] {
					j += 2
					if j > len(tokens) {
						return 0, false
					}
					continue
				}
				j++
				continue
			}
			consumedNext := false
			for k := 1; k < len(t); k++ {
				if strings.IndexByte("ugCDhprtTU", t[k]) >= 0 {
					if k+1 >= len(t) {
						consumedNext = true
					}
					break
				}
			}
			if consumedNext {
				j += 2
				if j > len(tokens) {
					return 0, false
				}
			} else {
				j++
			}
		}
		return j, true
	case "env":
		for j < len(tokens) {
			t := tokens[j].text
			if t == "--" {
				return j + 1, true
			}
			if len(t) < 2 || t[0] != '-' {
				return j, true
			}
			if strings.HasPrefix(t, "--") {
				if !strings.Contains(t, "=") && envLongArgFlags[t] {
					j += 2
					if j > len(tokens) {
						return 0, false
					}
					continue
				}
				j++
				continue
			}
			consumedNext := false
			for k := 1; k < len(t); k++ {
				if strings.IndexByte("uCSP", t[k]) >= 0 {
					if k+1 >= len(t) {
						consumedNext = true
					}
					break
				}
			}
			if consumedNext {
				j += 2
				if j > len(tokens) {
					return 0, false
				}
			} else {
				j++
			}
		}
		return j, true
	case "command":
		if tok.quoted {
			return i, true
		}
		for j < len(tokens) {
			t := tokens[j].text
			if t == "--" {
				return j + 1, true
			}
			if len(t) < 2 || t[0] != '-' {
				return j, true
			}
			if !strings.HasPrefix(t, "--") && strings.ContainsAny(t[1:], "vV") {
				return 0, false
			}
			j++
		}
		return j, true
	case "nohup":
		if j < len(tokens) && tokens[j].text == "--" {
			return j + 1, true
		}
		return j, true
	case "nice":
		for j < len(tokens) {
			t := tokens[j].text
			if t == "--" {
				return j + 1, true
			}
			if len(t) < 2 || t[0] != '-' {
				return j, true
			}
			if t == "-n" || t == "--adjustment" {
				j += 2
				if j > len(tokens) {
					return 0, false
				}
				continue
			}
			j++
		}
		return j, true
	case "time":
		if tok.quoted {
			return i, true
		}
		for j < len(tokens) {
			t := tokens[j].text
			if t == "--" {
				return j + 1, true
			}
			if t == "-p" {
				j++
				continue
			}
			return j, true
		}
		return j, true
	}
	return i, true
}

func isWrapperToken(tok token) bool {
	base := filepath.Base(tok.text)
	switch base {
	case "sudo", "env", "nohup", "nice":
		return true
	case "command", "time":
		return !tok.quoted
	}
	return false
}

func earliestUnquotedRedirOp(tok token, minPos int) (pos int, isLess bool, found bool) {
	best := -1
	for _, p := range tok.unquotedLess {
		if p >= minPos && (best < 0 || p < best) {
			best = p
			isLess = true
		}
	}
	for _, p := range tok.unquotedRedirects {
		if p >= minPos && (best < 0 || p < best) {
			best = p
			isLess = false
		}
	}
	return best, isLess, best >= 0
}

func redirOpEnd(tok token, opPos int, isLess bool) int {
	t := tok.text
	if isLess {
		if containsInt(tok.unquotedLess, opPos+1) {
			if containsInt(tok.unquotedLess, opPos+2) {
				return opPos + 3 // <<<
			}
			end := opPos + 2 // <<
			if end < len(t) && t[end] == '-' {
				end++ // <<-
			}
			return end
		}
		if containsInt(tok.unquotedRedirects, opPos+1) {
			return opPos + 2 // <>
		}
		if opPos+1 < len(t) && t[opPos+1] == '&' && (!tok.quoted || opPos+2 < len(t)) {
			return opPos + 2 // <&
		}
		return opPos + 1 // <
	}
	if containsInt(tok.unquotedRedirects, opPos+1) {
		return opPos + 2 // >>
	}
	if opPos+1 < len(t) && t[opPos+1] == '|' && containsInt(tok.unquotedPipes, opPos+1) {
		return opPos + 2 // >|
	}
	if opPos+1 < len(t) && t[opPos+1] == '&' && (!tok.quoted || opPos+2 < len(t)) {
		return opPos + 2 // >&
	}
	return opPos + 1 // >
}

func isValidRedirPrefix(prefix string, isLess bool) bool {
	if prefix == "" || isAllDigits(prefix) {
		return true
	}
	return !isLess && prefix == "&"
}

func isRedirOperandToken(tok token) bool {
	if !tok.quoted && (tok.text == ")" || tok.text == "}") {
		return false
	}
	if containsInt(tok.unquotedLess, 0) || containsInt(tok.unquotedRedirects, 0) {
		return false
	}
	return true
}

// skipLeadingRedirection advances past an unquoted shell redirection (and its
// attached or following-token operand) at tokens[i].
func skipLeadingRedirection(tokens []token, i int) (next int, matched bool, ok bool) {
	if i >= len(tokens) {
		return i, false, true
	}
	tok := tokens[i]
	opPos, isLess, found := earliestUnquotedRedirOp(tok, 0)
	if !found || !isValidRedirPrefix(tok.text[:opPos], isLess) {
		return i, false, true
	}
	for {
		opEnd := redirOpEnd(tok, opPos, isLess)
		if opEnd == len(tok.text) {
			if i+1 >= len(tokens) || !isRedirOperandToken(tokens[i+1]) {
				return 0, true, false
			}
			return i + 2, true, true
		}
		nextOp, nextIsLess, nextFound := earliestUnquotedRedirOp(tok, opEnd)
		if !nextFound {
			return i + 1, true, true
		}
		if nextOp == opEnd {
			return 0, true, false
		}
		opPos = nextOp
		isLess = nextIsLess
	}
}

// skipCommandPrefixes advances past unquoted compound control prefixes,
// environment assignments, leading redirections, and wrapper commands with their options.
func skipCommandPrefixes(tokens []token) (int, bool) {
	i := 0
	for i < len(tokens) {
		tok := tokens[i]
		if isUnquotedControlPrefix(tok) || isEnvAssignment(tok.text) {
			i++
			continue
		}
		if next, matched, ok := skipLeadingRedirection(tokens, i); matched {
			if !ok {
				return 0, false
			}
			i = next
			continue
		}
		if isWrapperToken(tok) {
			next, ok := skipWrapperOptions(tokens, i)
			if !ok {
				return 0, false
			}
			i = next
			continue
		}
		break
	}
	return i, true
}

func isShellExecWord(cmd string) bool {
	switch filepath.Base(cmd) {
	case "sh", "bash", "zsh", "dash", "ksh":
		return true
	}
	return false
}

// isShellHeredocExec reports whether tokens invoke a POSIX/compatible shell
// reading commands from stdin (so attached heredocs should be parsed as shell
// commands) rather than executing -c or running a script file.
func isShellHeredocExec(tokens []token) bool {
	seg := afterLastShellSep(tokens)
	cmdIdx, ok := skipCommandPrefixes(seg)
	if !ok || cmdIdx >= len(seg) || !isShellExecWord(seg[cmdIdx].text) {
		return false
	}
	readStdin := false
	endOfOptions := false
	for j := cmdIdx + 1; j < len(seg); {
		if next, matched, ok := skipLeadingRedirection(seg, j); matched {
			if !ok {
				return false
			}
			j = next
			continue
		}
		tok := seg[j]
		if !tok.quoted && (tok.text == ")" || tok.text == "}") {
			break
		}
		if endOfOptions {
			if !readStdin {
				return false
			}
			j++
			continue
		}
		arg := tok.text
		if arg == "--" || arg == "-" {
			endOfOptions = true
			j++
			continue
		}
		if strings.HasPrefix(arg, "--") {
			if arg == "--rcfile" || arg == "--init-file" {
				j += 2
				if j > len(seg) {
					return false
				}
				continue
			}
			j++
			continue
		}
		if len(arg) >= 2 && (arg[0] == '-' || arg[0] == '+') {
			consumedNext := false
			for k := 1; k < len(arg); k++ {
				ch := arg[k]
				if arg[0] == '-' && ch == 'c' {
					return false
				}
				if arg[0] == '-' && ch == 's' {
					readStdin = true
				}
				if ch == 'o' || ch == 'O' {
					if k+1 >= len(arg) {
						consumedNext = true
					}
					break
				}
			}
			if consumedNext {
				j += 2
				if j > len(seg) {
					return false
				}
			} else {
				j++
			}
			continue
		}
		if !readStdin {
			return false
		}
		endOfOptions = true
		j++
	}
	return true
}

// commandPosition reports whether only unquoted compound control prefixes,
// env assignments, or wrappers (with options) precede the command word since the
// last unquoted shell separator.
func commandPosition(prefix []token) bool {
	seg := afterLastShellSep(prefix)
	idx, ok := skipCommandPrefixes(seg)
	return ok && idx == len(seg)
}

// isGitMvPrefix reports whether prefix is [prefixes/wrappers...] git [global-flags...]
// with no subcommand yet, so `git [-C dir] mv src dst` and
// `if true; then git mv src dst; fi` are recognized while `git log --grep mv` is not.
func isGitMvPrefix(prefix []token) bool {
	seg := afterLastShellSep(prefix)
	i, ok := skipCommandPrefixes(seg)
	if !ok || i >= len(seg) || !isGitWord(seg[i].text) {
		return false
	}
	for j := i + 1; j < len(seg); j++ {
		t := seg[j].text
		if t == "--" {
			return false
		}
		if t == "-C" || t == "-c" || t == "--git-dir" || t == "--work-tree" {
			j++
			if j >= len(seg) {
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
