package runner

import "testing"

func TestExtractPass1(t *testing.T) {
	cases := []struct {
		name         string
		tokens, want []string
	}{
		{"redirect", []string{"echo", "x", ">", "out"}, []string{"out"}},
		{"tee", []string{"echo", "x", "|", "tee", "-a", "out.log"}, []string{"out.log"}},
		{"sed", []string{"sed", "-i", "s/a/b/", "cfg"}, []string{"cfg"}},
		{"cp", []string{"cp", "src", "dest"}, []string{"dest"}},
		{"fd dup", []string{"echo", "x", ">&2"}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := extractPass1(tc.tokens)
			if !equalStrings(got, tc.want) {
				t.Fatalf("got %#v want %#v", got, tc.want)
			}
		})
	}
}

// TestScrub pins the reference dedupe() scrub step (worktree-gate-legacy.sh:90-100):
// ".", "-", "&"-prefixed tokens and the /dev/null|/dev/stdout|/dev/stderr|/dev/fd/*
// special files are never write candidates, so the gate must not block on them.
func TestScrub(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"out.txt", "out.txt"},
		{"  out.txt  ", "out.txt"},
		{"", ""},
		{"   ", ""},
		{".", ""},
		{"-", ""},
		{"&1", ""},
		{"&*", ""},
		{"&2", ""},
		{"/dev/null", ""},
		{"/dev/stdout", ""},
		{"/dev/stderr", ""},
		{"/dev/fd/1", ""},
		{"/dev/fd/3", ""},
		{"/dev/fd/anything", ""},
		{"/dev/nullx", "/dev/nullx"}, // prefix only, not a real special file
		{"sub/file.txt", "sub/file.txt"},
		{"&file", ""}, // any &-prefixed token is fd duplication, not a path
	}
	for _, tc := range cases {
		t.Run(tc.in, func(t *testing.T) {
			if got := scrub(tc.in); got != tc.want {
				t.Fatalf("scrub(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

// TestExtractPass1Scrub pins scrub at the pass1 level: redirect and tee
// targets that are not real write destinations never yield a candidate.
func TestExtractPass1Scrub(t *testing.T) {
	cases := []struct {
		name         string
		tokens, want []string
	}{
		{"redirect dot", []string{"echo", "x", ">", "."}, nil},
		{"redirect dash", []string{"echo", "x", ">", "-"}, nil},
		{"redirect amp-star", []string{"echo", "x", ">", "&*"}, nil},
		{"redirect amp-1", []string{"echo", "x", ">", "&1"}, nil},
		{"redirect dev-null", []string{"echo", "x", ">", "/dev/null"}, nil},
		{"redirect dev-stdout", []string{"echo", "x", ">", "/dev/stdout"}, nil},
		{"redirect dev-stderr", []string{"echo", "x", ">", "/dev/stderr"}, nil},
		{"redirect dev-fd", []string{"echo", "x", ">", "/dev/fd/1"}, nil},
		{"tee dev-null", []string{"echo", "x", "|", "tee", "/dev/null"}, nil},
		{"tee amp-star", []string{"echo", "x", "|", "tee", "&*"}, nil},
		{"tee amp-1", []string{"echo", "x", "|", "tee", "&1"}, nil},
		{"real redirect kept", []string{"echo", "x", ">", "out"}, []string{"out"}},
		{"real tee kept", []string{"echo", "x", "|", "tee", "-a", "out.log"}, []string{"out.log"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := extractPass1(tc.tokens)
			if !equalStrings(got, tc.want) {
				t.Fatalf("got %#v want %#v", got, tc.want)
			}
		})
	}
}

// TestExtractPass1WriterForms pins the in-place editors (sed/perl, bundled
// short flags) and the target-directory forms (-t DIR) of cp/mv/install/ln:
// a protected-branch shell write through any of them must yield the real
// destination, never the source.
func TestExtractPass1WriterForms(t *testing.T) {
	cases := []struct {
		cmd  string
		want []string
	}{
		// in-place editors
		{"sed -i s/x/y/ file", []string{"file"}},
		{"sed -i.bak s/x/y/ file", []string{"file"}},
		{"sed -ni s/x/y/p file", []string{"file"}},
		{"sed --in-place=.bak s/x/y/ file", []string{"file"}},
		{"sed --in-place s/x/y/ file", []string{"file"}},
		{"perl -i -pe s/x/y/ file", []string{"file"}},
		{"perl -pi -e s/x/y/ file", []string{"file"}},
		{"perl -i.bak -pe s/x/y/ file", []string{"file"}},
		{"perl -pi.bak -e s/x/y/ file", []string{"file"}},
		{"perl -0777pi -e s/x/y/ file", []string{"file"}},
		{"perl -lpi -e s/x/y/ file", []string{"file"}},
		// not in-place: no candidate
		{"sed -n p file", nil},
		{"sed -e s/x/y/ file", nil},
		{"perl -pe s/x/y/ file", nil},
		{"perl -Mstrict script.pl", nil},
		{"perl -e print file", nil},
		// cp / mv / install / ln: last non-flag is the destination
		{"mv src DIR", []string{"DIR"}},
		{"cp src DIR", []string{"DIR"}},
		{"install src DEST", []string{"DEST"}},
		{"install -m 755 src DEST", []string{"DEST"}},
		{"ln -s target LINK", []string{"LINK"}},
		{"sudo ln -sf target LINK", []string{"LINK"}},
		// -t DIR / --target-directory resolve DIR, not the source
		{"mv -t DIR src", []string{"DIR"}},
		{"cp -t DIR src", []string{"DIR"}},
		{"cp -rt DIR src", []string{"DIR"}},
		{"cp -tDIR src", []string{"DIR"}},
		{"cp --target-directory=DIR src", []string{"DIR"}},
		{"cp --target-directory DIR src", []string{"DIR"}},
		{"mv --target-directory=DIR a b", []string{"DIR"}},
		{"install -t DIR src", []string{"DIR"}},
		{"install -m 644 -t DIR src", []string{"DIR"}},
		{"install --target-directory=DIR src", []string{"DIR"}},
		{"ln -t DIR src", []string{"DIR"}},
		{"ln -st DIR src", []string{"DIR"}},
		{"ln --target-directory=DIR src", []string{"DIR"}},
		// install/ln are only writers in command position, never as an argument
		{"npm install foo", nil},
		{"go install ./...", nil},
		{"git ln foo", nil},
		// tee/sed/perl/cp/mv are only writers in command position
		{"rg cp catalog/", nil},
		{"grep tee file.go", nil},
		{"git log --grep mv", nil},
		{"echo sed -i file", nil},
		{"rg perl -i file", nil},
		// wrappers still reach command position
		{"sudo tee out.log", []string{"out.log"}},
		{"env FOO=1 cp a b", []string{"b"}},
		{"FOO=1 mv a b", []string{"b"}},
		{"command sed -i s/a/b/ file", []string{"file"}},
		{"env perl -i -pe s/a/b/ file", []string{"file"}},
		// &> redirect
		{"cmd &> out.log", []string{"out.log"}},
	}
	for _, tc := range cases {
		t.Run(tc.cmd, func(t *testing.T) {
			tokens, ok := splitPOSIX(tc.cmd)
			if !ok {
				t.Fatalf("tokenize %q failed", tc.cmd)
			}
			if got := extractPass1(tokens); !equalStrings(got, tc.want) {
				t.Fatalf("extractPass1(%q) = %#v want %#v", tc.cmd, got, tc.want)
			}
		})
	}
}

func TestExtractConditionalsAndWrappersWithOptions(t *testing.T) {
	cases := []struct {
		name string
		cmd  string
		want []string
	}{
		// Conditionals and compound blocks
		{"if then cp", `if true; then cp src README.md; fi`, []string{"README.md"}},
		{"if condition cp", `if cp src README.md; then echo ok; fi`, []string{"README.md"}},
		{"while do tee", `while read x; do tee README.md; done`, []string{"README.md"}},
		{"until do mv", `until false; do mv a README.md; done`, []string{"README.md"}},
		{"if else sed -i", `if false; then echo ok; else sed -i 's/a/b/' README.md; fi`, []string{"README.md"}},
		{"bang mv", `! mv a README.md`, []string{"README.md"}},
		{"brace group tee", `{ tee README.md; }`, []string{"README.md"}},
		{"subshell parens mv", `( mv a README.md )`, []string{"README.md"}},
		{"if then git mv", `if true; then git mv a README.md; fi`, []string{"README.md"}},
		{"elif cp", `if false; then echo a; elif true; then cp src README.md; fi`, []string{"README.md"}},
		{"time -p cp", `time -p cp src README.md`, []string{"README.md"}},
		{"coproc tee", `coproc tee README.md`, []string{"README.md"}},
		// Wrappers with options
		{"sudo -E tee", `sudo -E tee README.md`, []string{"README.md"}},
		{"sudo -u root mv", `sudo -u root mv a README.md`, []string{"README.md"}},
		{"sudo -- cp", `sudo -- cp a README.md`, []string{"README.md"}},
		{"env -i FOO=1 cp", `env -i FOO=1 cp a README.md`, []string{"README.md"}},
		{"env -u BAR sed -i", `env -u BAR sed -i 's/a/b/' README.md`, []string{"README.md"}},
		{"env -C dir cp", `env -C /tmp cp a README.md`, []string{"README.md"}},
		{"env -- tee", `env -- tee README.md`, []string{"README.md"}},
		{"command -p cp", `command -p cp a README.md`, []string{"README.md"}},
		{"command -- mv", `command -- mv a README.md`, []string{"README.md"}},
		{"nohup tee", `nohup tee README.md`, []string{"README.md"}},
		{"nice -n 10 cp", `nice -n 10 cp a README.md`, []string{"README.md"}},
		{"chained wrappers and control", `if true; then sudo -u root env -i FOO=1 git -C . mv a README.md; fi`, []string{"README.md"}},
		// Negative cases: quoted control words, arguments after started command, query flags
		{"quoted if", `'if' cp src README.md`, nil},
		{"quoted brace", `'{' tee README.md`, nil},
		{"quoted bang", `'!' mv a README.md`, nil},
		{"echo if cp", `echo if cp a README.md`, nil},
		{"echo then tee", `echo then tee README.md`, nil},
		{"command -v tee", `command -v tee`, nil},
		{"env -u tee ls", `env -u tee ls`, nil},
		{"sudo -u mv ls", `sudo -u mv ls`, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ev := parseEventJSON(t, map[string]interface{}{
				"tool_name":  "Bash",
				"cwd":        t.TempDir(),
				"tool_input": map[string]interface{}{"command": tc.cmd},
			}, t.TempDir())
			var got []string
			for _, c := range ev.Candidates {
				got = append(got, c.Path)
			}
			if !equalStrings(got, tc.want) {
				t.Fatalf("ParseEvent(%q) candidates = %#v, want %#v", tc.cmd, got, tc.want)
			}
		})
	}
}

func TestExtractLeadingRedirections(t *testing.T) {
	cases := []struct {
		name string
		cmd  string
		want []string
	}{
		// Positives
		{"attached less tee", `<entrada tee README.md`, []string{"README.md"}},
		{"spaced less tee", `< entrada tee README.md`, []string{"README.md"}},
		{"quoted operand less tee", `<'entrada' tee README.md`, []string{"README.md"}},
		{"fd attached less cp", `0<entrada cp src README.md`, []string{"README.md"}},
		{"fd spaced less sed", `0< entrada sed -i 's/a/b/' README.md`, []string{"README.md"}},
		{"fd devnull attached cp", `2>/dev/null cp src README.md`, []string{"README.md"}},
		{"fd devnull spaced mv", `2> /dev/null mv a README.md`, []string{"README.md"}},
		{"less before env assign tee", `<entrada FOO=1 tee README.md`, []string{"README.md"}},
		{"env assign before less cp", `FOO=1 <entrada cp src README.md`, []string{"README.md"}},
		{"if then less tee", `if true; then <entrada tee README.md; fi`, []string{"README.md"}},
		{"fd devnull sudo wrapper tee", `2>/dev/null sudo -E tee README.md`, []string{"README.md"}},
		{"less git mv", `<entrada git mv a README.md`, []string{"README.md"}},
		{"heredoc prefix tee", "<<EOF tee README.md\nhi\nEOF", []string{"README.md"}},
		{"heredoc spaced prefix tee", "<< EOF tee README.md\nhi\nEOF", []string{"README.md"}},
		{"heredoc tab-stripped prefix tee", "<<-EOF tee README.md\n\thi\n\tEOF", []string{"README.md"}},
		{"heredoc tab-stripped spaced prefix tee", "<<- EOF tee README.md\n\thi\n\tEOF", []string{"README.md"}},
		{"heredoc quoted delim prefix tee", "<<'EOF' tee README.md\nhi\nEOF", []string{"README.md"}},
		{"leading output redirect cp extracts both", `>out.txt cp src README.md`, []string{"out.txt", "README.md"}},
		{"leading spaced output redirect cp extracts both", `> out.txt cp src README.md`, []string{"out.txt", "README.md"}},
		{"leading append redirect cp extracts both", `>>out.txt cp src README.md`, []string{"out.txt", "README.md"}},
		{"leading spaced append redirect cp extracts both", `>> out.txt cp src README.md`, []string{"out.txt", "README.md"}},
		{"leading noclobber redirect cp extracts both", `>|out.txt cp src README.md`, []string{"out.txt", "README.md"}},
		{"leading spaced noclobber redirect cp extracts both", `>| out.txt cp src README.md`, []string{"out.txt", "README.md"}},
		{"leading combined redirect cp extracts both", `&>out.txt cp src README.md`, []string{"out.txt", "README.md"}},
		{"leading spaced combined redirect cp extracts both", `&> out.txt cp src README.md`, []string{"out.txt", "README.md"}},
		{"leading combined append cp extracts both", `&>>out.txt cp src README.md`, []string{"out.txt", "README.md"}},
		{"leading spaced combined append cp extracts both", `&>> out.txt cp src README.md`, []string{"out.txt", "README.md"}},
		{"leading rw redirect tee extracts both", `<>rwfile tee README.md`, []string{"rwfile", "README.md"}},
		{"leading spaced rw redirect tee extracts both", `<> rwfile tee README.md`, []string{"rwfile", "README.md"}},
		{"leading fd dup in attached tee", `<&0 tee README.md`, []string{"README.md"}},
		{"leading fd dup in spaced tee", `<& 0 tee README.md`, []string{"README.md"}},
		{"leading fd close in tee", `<&- tee README.md`, []string{"README.md"}},
		{"leading here-string attached tee", `<<<word tee README.md`, []string{"README.md"}},
		{"leading here-string spaced tee", `<<< word tee README.md`, []string{"README.md"}},
		{"leading fd dup 2>&1 cp", `2>&1 cp src README.md`, []string{"README.md"}},
		{"leading fd dup >&2 cp", `>&2 cp src README.md`, []string{"README.md"}},
		{"leading fd dup >& 2 cp", `>& 2 cp src README.md`, []string{"README.md"}},
		// Attached less after command word and trailing redirects after command args
		{"tee attached less", `tee<entrada README.md`, []string{"README.md"}},
		{"cp attached less", `cp<entrada src README.md`, []string{"README.md"}},
		{"cp trailing fd devnull", `cp src README.md 2>/dev/null`, []string{"README.md"}},
		{"cp trailing outside redirect", `cp src README.md > /tmp/log.txt`, []string{"/tmp/log.txt", "README.md"}},
		{"sed -i trailing fd devnull", `sed -i 's/a/b/' README.md 2>/dev/null`, []string{"README.md"}},
		{"tee outside with trailing input redirect", `tee /tmp/out.txt <entrada`, []string{"/tmp/out.txt"}},
		// Negatives
		{"single-quoted less prefix", `'<entrada' tee README.md`, nil},
		{"double-quoted less prefix", `"<entrada" tee README.md`, nil},
		{"echo quoted less then tee", `echo '<entrada' tee README.md`, nil},
		{"leading less read-only rg", `<entrada rg foo`, nil},
		{"leading less read-only rg pass2 pattern", `<entrada rg 'open("a.txt", "w")'`, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ev := parseEventJSON(t, map[string]interface{}{
				"tool_name":  "Bash",
				"cwd":        t.TempDir(),
				"tool_input": map[string]interface{}{"command": tc.cmd},
			}, t.TempDir())
			var got []string
			for _, c := range ev.Candidates {
				got = append(got, c.Path)
			}
			if !equalStrings(got, tc.want) {
				t.Fatalf("ParseEvent(%q) candidates = %#v, want %#v", tc.cmd, got, tc.want)
			}
		})
	}
}

func TestExtractAttachedOutputRedirects(t *testing.T) {
	cases := []struct {
		name string
		cmd  string
		want []string
	}{
		{"tee >", `tee>/dev/null README.md`, []string{"README.md"}},
		{"tee >>", `tee>>/dev/null README.md`, []string{"README.md"}},
		{"tee >|", `tee>|/dev/null README.md`, []string{"README.md"}},
		{"tee &>", `tee&>/dev/null README.md`, []string{"README.md"}},
		{"tee &>>", `tee&>>/dev/null README.md`, []string{"README.md"}},
		{"tee >&2", `tee>&2 README.md`, []string{"README.md"}},
		{"cp >", `cp>/dev/null src README.md`, []string{"README.md"}},
		{"cp trailing arg >", `cp src README.md>/dev/null`, []string{"README.md"}},
		{"mv trailing arg >", `mv src README.md>/dev/null`, []string{"README.md"}},
		{"sed -i trailing arg >", `sed -i 's/a/b/' README.md>/dev/null`, []string{"README.md"}},
		{"bash > heredoc", "bash>/dev/null <<EOF\ncp src README.md\nEOF", []string{"README.md"}},
		{"fd 2> cp", `2>/dev/null cp src README.md`, []string{"README.md"}},
		{"fd 2>&1", `2>&1`, nil},
		{"fd 3<> tee", `3<>file tee README.md`, []string{"file", "README.md"}},
		{"fd 0< tee", `0<entrada tee README.md`, []string{"README.md"}},
		{"quoted 0< tee ignored", `'0'<entrada tee README.md`, nil},
		{"quoted 2> cp ignored", `'2'>/dev/null cp src README.md`, nil},
		{"fd 2>out>err tee", `2>out>err tee README.md`, []string{"out", "err", "README.md"}},
		{"echo quoted amp >", `echo '&'>README.md`, []string{"README.md"}},
		{"quoted tee>/dev/null", `'tee>/dev/null' README.md`, nil},
		{"echo quoted tee>/dev/null", `echo 'tee>/dev/null' README.md`, nil},
		{"echo quoted 2 >", `echo "2">/dev/null`, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ev := parseEventJSON(t, map[string]interface{}{
				"tool_name":  "Bash",
				"cwd":        t.TempDir(),
				"tool_input": map[string]interface{}{"command": tc.cmd},
			}, t.TempDir())
			var got []string
			for _, c := range ev.Candidates {
				got = append(got, c.Path)
			}
			if !equalStrings(got, tc.want) {
				t.Fatalf("ParseEvent(%q) candidates = %#v, want %#v", tc.cmd, got, tc.want)
			}
		})
	}
}
