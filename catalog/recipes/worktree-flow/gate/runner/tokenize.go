package runner

import (
	"encoding/json"
	"io"
	"strings"
)

func tokenizeRun(stdin io.Reader, stdout io.Writer) int {
	data, err := io.ReadAll(stdin)
	if err != nil {
		return 0
	}
	command := string(data)
	var input struct {
		Command string `json:"command"`
	}
	if json.Unmarshal(data, &input) == nil && input.Command != "" {
		command = input.Command
	}
	tokens, ok := splitPOSIX(command)
	if !ok {
		tokens = []string{}
	}
	_ = json.NewEncoder(stdout).Encode(struct {
		Tokens []string `json:"tokens"`
		Error  bool     `json:"error"`
	}{Tokens: tokens, Error: !ok})
	return 0
}

type token struct {
	text              string
	quoted            bool
	unquotedRedirects []int
	unquotedLess      []int
	unquotedPipes     []int
	start             int
	end               int
}

func splitPOSIX(input string) ([]string, bool) {
	rich, ok := splitPOSIXTokens(input)
	if !ok {
		return nil, false
	}
	out := make([]string, 0, len(rich))
	for _, t := range rich {
		if !t.quoted && t.text == "\n" {
			continue
		}
		out = append(out, t.text)
	}
	return out, true
}

// splitPOSIXTokens replicates python3 shlex.split(cmd, posix=True) token-for-token
// while preserving quote metadata and treating unquoted newlines as command
// separators.
func splitPOSIXTokens(input string) ([]token, bool) {
	tokens := []token{}
	var current []byte
	state := byte('b') // 'b' outside quotes, 's' single, 'd' double
	escaped := false   // inside double quotes or outside quotes: pending backslash
	sawQuote := false
	var unquotedRedirs []int
	var unquotedLess []int
	var unquotedPipes []int
	started := false
	tokStart := -1
	flush := func(end int) {
		tokens = append(tokens, token{
			text:              string(current),
			quoted:            sawQuote,
			unquotedRedirects: unquotedRedirs,
			unquotedLess:      unquotedLess,
			unquotedPipes:     unquotedPipes,
			start:             tokStart,
			end:               end,
		})
		current = current[:0]
		sawQuote = false
		unquotedRedirs = nil
		unquotedLess = nil
		unquotedPipes = nil
		started = false
		tokStart = -1
	}
	markStart := func(i int) {
		if !started {
			tokStart = i
			started = true
		}
	}
	for i := 0; i < len(input); i++ {
		c := input[i]
		if state == 's' {
			if c == '\'' {
				state = 'b'
			} else {
				current = append(current, c)
			}
			markStart(i)
			continue
		}
		if state == 'd' {
			if escaped {
				// shlex keeps the backslash literally except before the quote
				// itself or another backslash inside double quotes.
				if c == '"' || c == '\\' {
					current = append(current, c)
				} else {
					current = append(current, '\\', c)
				}
				escaped = false
			} else if c == '"' {
				state = 'b'
			} else if c == '\\' {
				escaped = true
			} else {
				current = append(current, c)
			}
			markStart(i)
			continue
		}
		if escaped { // outside quotes: backslash escapes any char
			current = append(current, c)
			escaped = false
			markStart(i)
			continue
		}
		if c == '\\' {
			escaped = true
			sawQuote = true
			markStart(i)
			continue
		}
		if c == '\'' {
			state = 's'
			sawQuote = true
			markStart(i)
			continue
		}
		if c == '"' {
			state = 'd'
			sawQuote = true
			markStart(i)
			continue
		}
		if c == '\n' {
			if started {
				flush(i)
			}
			if len(tokens) > 0 && (tokens[len(tokens)-1].text != "\n" || tokens[len(tokens)-1].quoted) {
				tokens = append(tokens, token{text: "\n", start: i, end: i + 1})
			}
			continue
		}
		if c == ' ' || c == '\t' || c == '\r' {
			if started {
				flush(i)
			}
			continue
		}
		if c == '>' {
			unquotedRedirs = append(unquotedRedirs, len(current))
		} else if c == '<' {
			unquotedLess = append(unquotedLess, len(current))
		} else if c == '|' {
			unquotedPipes = append(unquotedPipes, len(current))
		}
		current = append(current, c)
		markStart(i)
	}
	if escaped || state != 'b' {
		return nil, false
	}
	if started {
		flush(len(input))
	}
	return tokens, true
}

type shellSegment struct {
	tokens   []token
	strs     []string
	sep      string
	raw      string
	heredocs []string
}

type pendingHeredoc struct {
	delim     string
	stripTabs bool
	segIdx    int
}

// splitShellSegments tokenizes a shell command for gate extraction: it splits
// unquoted command operators (;, &&, ||, |&, |, &, \n) even when attached
// without spaces, preserves quoted/escaped operators, and attaches heredoc
// bodies to their owning command segment without splitting them by newline.
func splitShellSegments(input string) ([]shellSegment, bool) {
	var segs []shellSegment
	curTokens := []token{}
	curSep := ""
	var heredocBodies [][]string
	var pending []pendingHeredoc

	var current []byte
	state := byte('b')
	escaped := false
	sawQuote := false
	var unquotedRedirs []int
	var unquotedLess []int
	var unquotedPipes []int
	started := false
	tokStart := -1

	markStart := func(i int) {
		if !started {
			tokStart = i
			started = true
		}
	}
	flushTok := func(end int) {
		curTokens = append(curTokens, token{
			text:              string(current),
			quoted:            sawQuote,
			unquotedRedirects: unquotedRedirs,
			unquotedLess:      unquotedLess,
			unquotedPipes:     unquotedPipes,
			start:             tokStart,
			end:               end,
		})
		current = current[:0]
		sawQuote = false
		unquotedRedirs = nil
		unquotedLess = nil
		unquotedPipes = nil
		started = false
		tokStart = -1
	}
	finishSeg := func(nextSep string) {
		strs := make([]string, len(curTokens))
		raw := ""
		if len(curTokens) > 0 {
			for idx, tok := range curTokens {
				strs[idx] = tok.text
			}
			raw = input[curTokens[0].start:curTokens[len(curTokens)-1].end]
		}
		segs = append(segs, shellSegment{
			tokens: curTokens,
			strs:   strs,
			sep:    curSep,
			raw:    raw,
		})
		heredocBodies = append(heredocBodies, nil)
		curTokens = []token{}
		curSep = nextSep
	}

	for i := 0; i < len(input); i++ {
		c := input[i]
		if state == 's' {
			if c == '\'' {
				state = 'b'
			} else {
				current = append(current, c)
			}
			markStart(i)
			continue
		}
		if state == 'd' {
			if escaped {
				if c == '"' || c == '\\' {
					current = append(current, c)
				} else {
					current = append(current, '\\', c)
				}
				escaped = false
			} else if c == '"' {
				state = 'b'
			} else if c == '\\' {
				escaped = true
			} else {
				current = append(current, c)
			}
			markStart(i)
			continue
		}
		if escaped {
			current = append(current, c)
			escaped = false
			markStart(i)
			continue
		}
		if c == '\\' {
			escaped = true
			sawQuote = true
			markStart(i)
			continue
		}
		if c == '\'' {
			state = 's'
			sawQuote = true
			markStart(i)
			continue
		}
		if c == '"' {
			state = 'd'
			sawQuote = true
			markStart(i)
			continue
		}
		if c == '\n' {
			if started {
				flushTok(i)
			}
			if len(pending) > 0 {
				// Complete the current segment on this header line so heredoc
				// bodies attach by segment index, then advance past all bodies.
				segCountBefore := len(segs)
				finishSeg("\n")
				pos := i + 1
				for _, h := range pending {
					bodyStart := pos
					bodyEnd := len(input)
					for pos <= len(input) {
						if pos == len(input) {
							bodyEnd = pos
							break
						}
						nl := strings.IndexByte(input[pos:], '\n')
						var line string
						nextPos := len(input)
						if nl >= 0 {
							line = input[pos : pos+nl]
							nextPos = pos + nl + 1
						} else {
							line = input[pos:]
						}
						trimmed := strings.TrimSuffix(line, "\r")
						if h.stripTabs {
							trimmed = strings.TrimLeft(trimmed, "\t")
						}
						if trimmed == h.delim {
							bodyEnd = pos
							pos = nextPos
							break
						}
						pos = nextPos
						if nl < 0 {
							bodyEnd = len(input)
							break
						}
					}
					if h.segIdx < len(segs) {
						body := input[bodyStart:bodyEnd]
						if body != "" {
							heredocBodies[h.segIdx] = append(heredocBodies[h.segIdx], body)
						}
					} else if h.segIdx == segCountBefore {
						// Should already be flushed into segs above.
						body := input[bodyStart:bodyEnd]
						if body != "" && len(heredocBodies) > 0 {
							idx := len(heredocBodies) - 1
							heredocBodies[idx] = append(heredocBodies[idx], body)
						}
					}
				}
				pending = nil
				i = pos - 1
				continue
			}
			if len(curTokens) > 0 || (len(segs) > 0 && curSep != "\n") {
				finishSeg("\n")
			}
			continue
		}
		if c == ' ' || c == '\t' || c == '\r' {
			if started {
				flushTok(i)
			}
			continue
		}
		if c == ';' {
			if started {
				flushTok(i)
			}
			finishSeg(";")
			continue
		}
		if c == '|' {
			// Preserve noclobber >| as part of the redirect token.
			if len(unquotedRedirs) > 0 && unquotedRedirs[len(unquotedRedirs)-1] == len(current)-1 {
				unquotedPipes = append(unquotedPipes, len(current))
				current = append(current, c)
				markStart(i)
				continue
			}
			if started {
				flushTok(i)
			}
			if i+1 < len(input) && input[i+1] == '|' {
				finishSeg("||")
				i++
			} else if i+1 < len(input) && input[i+1] == '&' {
				finishSeg("|&")
				i++
			} else {
				finishSeg("|")
			}
			continue
		}
		if c == '&' {
			// Preserve >& / <& fd duplication and &> / &>> combined redirects.
			if (len(unquotedRedirs) > 0 && unquotedRedirs[len(unquotedRedirs)-1] == len(current)-1) ||
				(len(unquotedLess) > 0 && unquotedLess[len(unquotedLess)-1] == len(current)-1) {
				current = append(current, c)
				markStart(i)
				continue
			}
			if i+1 < len(input) && input[i+1] == '>' {
				if started {
					flushTok(i)
				}
				current = append(current, c)
				markStart(i)
				continue
			}
			if started {
				flushTok(i)
			}
			if i+1 < len(input) && input[i+1] == '&' {
				finishSeg("&&")
				i++
			} else {
				finishSeg("&")
			}
			continue
		}
		if c == '<' && started && !(!sawQuote && isAllDigits(string(current))) {
			flushTok(i)
		}
		if c == '<' && i+1 < len(input) && input[i+1] == '<' {
			if i+2 < len(input) && input[i+2] == '<' {
				// Here-string <<<: consume all three '<' without queuing heredoc.
				markStart(i)
				base := len(current)
				unquotedLess = append(unquotedLess, base, base+1, base+2)
				current = append(current, '<', '<', '<')
				i += 2
				continue
			}
			k := i + 2
			stripTabs := false
			if k < len(input) && input[k] == '-' {
				stripTabs = true
				k++
			}
			if delim, ok := parseHeredocDelim(input, k); ok {
				pending = append(pending, pendingHeredoc{
					delim:     delim,
					stripTabs: stripTabs,
					segIdx:    len(segs),
				})
			}
			markStart(i)
			base := len(current)
			unquotedLess = append(unquotedLess, base, base+1)
			current = append(current, '<', '<')
			i++
			continue
		}
		if c == '>' {
			if started {
				keepAttached := (!sawQuote && (isAllDigits(string(current)) || string(current) == "&")) ||
					(len(unquotedRedirs) > 0 && unquotedRedirs[len(unquotedRedirs)-1] == len(current)-1) ||
					(len(unquotedLess) > 0 && unquotedLess[len(unquotedLess)-1] == len(current)-1 &&
						!(len(unquotedLess) >= 2 && unquotedLess[len(unquotedLess)-2] == len(current)-2))
				if !keepAttached {
					flushTok(i)
				}
			}
			unquotedRedirs = append(unquotedRedirs, len(current))
		} else if c == '<' {
			unquotedLess = append(unquotedLess, len(current))
		}
		current = append(current, c)
		markStart(i)
	}
	if escaped || state != 'b' {
		return nil, false
	}
	if started {
		flushTok(len(input))
	}
	if len(curTokens) > 0 || curSep != "" {
		finishSeg("")
	}
	for idx := range segs {
		if len(heredocBodies[idx]) > 0 {
			segs[idx].heredocs = heredocBodies[idx]
			segs[idx].raw += "\n" + strings.Join(heredocBodies[idx], "\n")
		}
	}
	return segs, true
}

func parseHeredocDelim(input string, pos int) (string, bool) {
	for pos < len(input) && (input[pos] == ' ' || input[pos] == '\t') {
		pos++
	}
	if pos >= len(input) {
		return "", false
	}
	var delim []byte
	state := byte('b')
	escaped := false
	sawDelimQuote := false
	started := false
	for i := pos; i < len(input); i++ {
		c := input[i]
		if state == 's' {
			if c == '\'' {
				state = 'b'
			} else {
				delim = append(delim, c)
			}
			started = true
			continue
		}
		if state == 'd' {
			if escaped {
				if c == '"' || c == '\\' {
					delim = append(delim, c)
				} else {
					delim = append(delim, '\\', c)
				}
				escaped = false
			} else if c == '"' {
				state = 'b'
			} else if c == '\\' {
				escaped = true
			} else {
				delim = append(delim, c)
			}
			started = true
			continue
		}
		if escaped {
			delim = append(delim, c)
			escaped = false
			started = true
			continue
		}
		if c == '\\' {
			escaped = true
			sawDelimQuote = true
			started = true
			continue
		}
		if c == '\'' {
			state = 's'
			sawDelimQuote = true
			started = true
			continue
		}
		if c == '"' {
			state = 'd'
			sawDelimQuote = true
			started = true
			continue
		}
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == ';' || c == '&' || c == '|' || c == '<' || c == '>' {
			break
		}
		delim = append(delim, c)
		started = true
	}
	if !started || escaped || state != 'b' {
		return "", false
	}
	if len(delim) == 0 && !sawDelimQuote {
		return "", false
	}
	return string(delim), true
}
