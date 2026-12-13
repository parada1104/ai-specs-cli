package runner

import (
	"reflect"
	"testing"
)

func TestSplitPOSIX(t *testing.T) {
	cases := []struct {
		name, input string
		want        []string
		ok          bool
	}{
		{"words", "echo x", []string{"echo", "x"}, true},
		{"single", "echo 'hello world'", []string{"echo", "hello world"}, true},
		{"double", `echo "hello world"`, []string{"echo", "hello world"}, true},
		{"escape", `echo hello\ world`, []string{"echo", "hello world"}, true},
		{"hash is ordinary", "echo x # ignored", []string{"echo", "x", "#", "ignored"}, true},
		{"hash at token start", "# comment", []string{"#", "comment"}, true},
		{"unbalanced", `echo "x`, nil, false},
		{"trailing slash", `echo x\`, nil, false},
		{"newline whitespace parity", "cd /a\necho x", []string{"cd", "/a", "echo", "x"}, true},
		{"quoted newline is not separator", "echo 'a\nb'", []string{"echo", "a\nb"}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := splitPOSIX(tc.input)
			if ok != tc.ok || !equalStrings(got, tc.want) {
				t.Fatalf("got %#v,%v want %#v,%v", got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestSplitPOSIXTokensNewlineSeparator(t *testing.T) {
	toks, ok := splitPOSIXTokens("cd /a\necho x")
	if !ok {
		t.Fatal("splitPOSIXTokens failed")
	}
	got := make([]string, len(toks))
	for i, tok := range toks {
		got[i] = tok.text
	}
	want := []string{"cd", "/a", "\n", "echo", "x"}
	if !equalStrings(got, want) {
		t.Fatalf("got %#v want %#v", got, want)
	}
	if toks[2].quoted {
		t.Fatalf("newline separator must not be marked quoted: %+v", toks[2])
	}
	qToks, ok := splitPOSIXTokens("echo 'a\nb'")
	if !ok || len(qToks) != 2 || !qToks[1].quoted || qToks[1].text != "a\nb" {
		t.Fatalf("quoted newline tokens = %+v, ok=%v", qToks, ok)
	}
}

func TestSplitPOSIXTokensRedirectOffsets(t *testing.T) {
	toks, ok := splitPOSIXTokens(`"1>/tmp/fake">README.md`)
	if !ok || len(toks) != 1 {
		t.Fatalf("splitPOSIXTokens = %+v, ok=%v", toks, ok)
	}
	if want := []int{11}; !reflect.DeepEqual(toks[0].unquotedRedirects, want) {
		t.Fatalf("unquotedRedirects = %v, want %v (text=%q)", toks[0].unquotedRedirects, want, toks[0].text)
	}

	pipeToks, ok := splitPOSIXTokens(`>| >'|'`)
	if !ok || len(pipeToks) != 2 {
		t.Fatalf("splitPOSIXTokens noclobber = %+v, ok=%v", pipeToks, ok)
	}
	if !reflect.DeepEqual(pipeToks[0].unquotedRedirects, []int{0}) || !reflect.DeepEqual(pipeToks[0].unquotedPipes, []int{1}) {
		t.Fatalf("unquoted >| = %+v", pipeToks[0])
	}
	if !reflect.DeepEqual(pipeToks[1].unquotedRedirects, []int{0}) || len(pipeToks[1].unquotedPipes) != 0 {
		t.Fatalf("quoted >'|' must not record unquoted pipe: %+v", pipeToks[1])
	}
}
