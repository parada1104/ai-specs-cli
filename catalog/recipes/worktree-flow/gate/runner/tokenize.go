package runner

import (
	"encoding/json"
	"io"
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
	var unquotedPipes []int
	started := false
	tokStart := -1
	flush := func(end int) {
		tokens = append(tokens, token{
			text:              string(current),
			quoted:            sawQuote,
			unquotedRedirects: unquotedRedirs,
			unquotedPipes:     unquotedPipes,
			start:             tokStart,
			end:               end,
		})
		current = current[:0]
		sawQuote = false
		unquotedRedirs = nil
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
