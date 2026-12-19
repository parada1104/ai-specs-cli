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

func TestSplitUnquotedLessAndHeredocs(t *testing.T) {
	toks, ok := splitPOSIXTokens(`<'entrada' '<quoted>' <<<word`)
	if !ok || len(toks) != 3 {
		t.Fatalf("splitPOSIXTokens = %+v, ok=%v", toks, ok)
	}
	if !reflect.DeepEqual(toks[0].unquotedLess, []int{0}) {
		t.Fatalf("<'entrada' unquotedLess = %v, want [0]", toks[0].unquotedLess)
	}
	if len(toks[1].unquotedLess) != 0 {
		t.Fatalf("'<quoted>' must not record unquotedLess: %v", toks[1].unquotedLess)
	}
	if !reflect.DeepEqual(toks[2].unquotedLess, []int{0, 1, 2}) {
		t.Fatalf("<<<word unquotedLess = %v, want [0 1 2]", toks[2].unquotedLess)
	}

	segs, ok := splitShellSegments("<&0 bash <<'EOF'\ncp src README.md\nEOF")
	if !ok || len(segs) < 1 {
		t.Fatalf("splitShellSegments = %+v, ok=%v", segs, ok)
	}
	if len(segs[0].tokens) != 3 || segs[0].tokens[0].text != "<&0" || !reflect.DeepEqual(segs[0].tokens[0].unquotedLess, []int{0}) {
		t.Fatalf("<&0 token = %+v", segs[0].tokens)
	}
	if !reflect.DeepEqual(segs[0].tokens[2].unquotedLess, []int{0, 1}) {
		t.Fatalf("<<'EOF' unquotedLess = %v, want [0 1]", segs[0].tokens[2].unquotedLess)
	}
	if !reflect.DeepEqual(segs[0].heredocs, []string{"cp src README.md\n"}) {
		t.Fatalf("heredocs = %#v, want [\"cp src README.md\\n\"]", segs[0].heredocs)
	}

	splitCases := []struct {
		name string
		in   string
		want []string
	}{
		{"bash attached heredoc", "bash<<EOF\ncp src README.md\nEOF", []string{"bash", "<<EOF"}},
		{"bash -e attached heredoc", "bash -e<<doc\ncp src README.md\ndoc", []string{"bash", "-e", "<<doc"}},
		{"tee attached input redirect", `tee<entrada README.md`, []string{"tee", "<entrada", "README.md"}},
		{"cp attached input redirect", `cp<entrada src README.md`, []string{"cp", "<entrada", "src", "README.md"}},
		{"fd out then attached less", `2>out<in`, []string{"2>out", "<in"}},
		{"fd less stays attached", `0<entrada`, []string{"0<entrada"}},
		{"fd heredoc stays attached", "3<<EOF\nhi\nEOF", []string{"3<<EOF"}},
		{"quoted less stays single token", `'a<b'`, []string{"a<b"}},
	}
	for _, tc := range splitCases {
		t.Run(tc.name, func(t *testing.T) {
			s, ok := splitShellSegments(tc.in)
			if !ok || len(s) < 1 {
				t.Fatalf("splitShellSegments(%q) = %+v, ok=%v", tc.in, s, ok)
			}
			if !equalStrings(s[0].strs, tc.want) {
				t.Fatalf("splitShellSegments(%q) strs = %#v, want %#v", tc.in, s[0].strs, tc.want)
			}
		})
	}
}

func TestSplitShellSegmentsAttachedOutputRedirects(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want []string
	}{
		{"tee >", `tee>/dev/null README.md`, []string{"tee", ">/dev/null", "README.md"}},
		{"tee >>", `tee>>/dev/null README.md`, []string{"tee", ">>/dev/null", "README.md"}},
		{"tee >|", `tee>|/dev/null README.md`, []string{"tee", ">|/dev/null", "README.md"}},
		{"tee &>", `tee&>/dev/null README.md`, []string{"tee", "&>/dev/null", "README.md"}},
		{"tee &>>", `tee&>>/dev/null README.md`, []string{"tee", "&>>/dev/null", "README.md"}},
		{"tee >&2", `tee>&2 README.md`, []string{"tee", ">&2", "README.md"}},
		{"cp arg >", `cp src README.md>/dev/null`, []string{"cp", "src", "README.md", ">/dev/null"}},
		{"fd 2>", `2>/dev/null`, []string{"2>/dev/null"}},
		{"quoted digit before >", `'2'>/dev/null`, []string{"2", ">/dev/null"}},
		{"quoted digit before <", `'0'<entrada`, []string{"0", "<entrada"}},
		{"quoted amp before >", `'&'>README.md`, []string{"&", ">README.md"}},
		{"fd 3<>", `3<>file`, []string{"3<>file"}},
		{"quoted tee>/dev/null", `'tee>/dev/null' README.md`, []string{"tee>/dev/null", "README.md"}},
		{"chained 2>out>err", `2>out>err tee README.md`, []string{"2>out", ">err", "tee", "README.md"}},
		{"quoted prefix foo'bar'>out", `foo'bar'>out`, []string{"foobar", ">out"}},
		{"quoted prefix foo'bar'>|out", `foo'bar'>|out`, []string{"foobar", ">|out"}},
		{"chained a>b>c", `a>b>c`, []string{"a", ">b", ">c"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, ok := splitShellSegments(tc.in)
			if !ok || len(s) < 1 {
				t.Fatalf("splitShellSegments(%q) = %+v, ok=%v", tc.in, s, ok)
			}
			if !equalStrings(s[0].strs, tc.want) {
				t.Fatalf("splitShellSegments(%q) strs = %#v, want %#v", tc.in, s[0].strs, tc.want)
			}
		})
	}
}
