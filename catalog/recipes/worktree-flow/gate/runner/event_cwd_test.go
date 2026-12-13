package runner

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestParseEventCwdNormalization proves the event-cwd normalization contract
// directly on ParseEvent (stabilize-workspace-context 2.2): outer whitespace
// is trimmed from a string before the absolute-existing-directory check; any
// unusable value falls back to the supplied process cwd; internal path bytes
// are preserved. Path and shell events share the same normalization.
func TestParseEventCwdNormalization(t *testing.T) {
	processCwd := filepath.Join(t.TempDir(), "process-cwd")
	if err := os.MkdirAll(processCwd, 0o755); err != nil {
		t.Fatal(err)
	}
	valid := t.TempDir()
	// Directory with an internal space: proves trimming never touches inner bytes.
	internalSpace := filepath.Join(t.TempDir(), "a b")
	if err := os.MkdirAll(internalSpace, 0o755); err != nil {
		t.Fatal(err)
	}
	plainFile := filepath.Join(t.TempDir(), "file.txt")
	if err := os.WriteFile(plainFile, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	nonexistent := filepath.Join(t.TempDir(), "does-not-exist")

	pathEvent := func(cwd interface{}, filePath string) map[string]interface{} {
		m := map[string]interface{}{
			"event":     "pre-tool-use",
			"tool_name": "Write",
			"tool_input": map[string]interface{}{
				"file_path": filePath,
			},
		}
		if cwd != nil {
			m["cwd"] = cwd
		}
		return m
	}
	shellEvent := func(cwd interface{}, command string) map[string]interface{} {
		m := map[string]interface{}{
			"event":     "pre-tool-use",
			"tool_name": "Bash",
			"tool_input": map[string]interface{}{
				"command": command,
			},
		}
		if cwd != nil {
			m["cwd"] = cwd
		}
		return m
	}

	cases := []struct {
		name string
		raw  map[string]interface{}
		want string
		mode string
	}{
		{"path valid trimmed", pathEvent("  "+valid+"  ", "a.py"), valid, "path"},
		{"path valid trimmed internal space", pathEvent("\t"+internalSpace+"\n", "a.py"), internalSpace, "path"},
		{"path missing cwd", pathEvent(nil, "a.py"), processCwd, "path"},
		{"path whitespace only", pathEvent("   ", "a.py"), processCwd, "path"},
		{"path relative", pathEvent("relative/dir", "a.py"), processCwd, "path"},
		{"path nonexistent", pathEvent(nonexistent, "a.py"), processCwd, "path"},
		{"path non-directory", pathEvent(plainFile, "a.py"), processCwd, "path"},
		{"path non-string cwd", pathEvent(123, "a.py"), processCwd, "path"},
		{"shell valid trimmed", shellEvent("  "+valid+"  ", "echo x > out"), valid, "shell"},
		{"shell missing cwd", shellEvent(nil, "echo x > out"), processCwd, "shell"},
		{"shell whitespace only", shellEvent("   ", "echo x > out"), processCwd, "shell"},
		{"shell relative", shellEvent("relative/dir", "echo x > out"), processCwd, "shell"},
		{"shell nonexistent", shellEvent(nonexistent, "echo x > out"), processCwd, "shell"},
		{"shell non-string cwd", shellEvent(true, "echo x > out"), processCwd, "shell"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data, err := json.Marshal(tc.raw)
			if err != nil {
				t.Fatal(err)
			}
			ev := ParseEvent(strings.NewReader(string(data)), processCwd)
			if ev.Cwd != tc.want {
				t.Fatalf("Cwd = %q, want %q", ev.Cwd, tc.want)
			}
			if ev.Mode != tc.mode {
				t.Fatalf("Mode = %q, want %q", ev.Mode, tc.mode)
			}
		})
	}
}

func parseEventJSON(t *testing.T, raw map[string]interface{}, processCwd string) Event {
	t.Helper()
	data, err := json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	return ParseEvent(strings.NewReader(string(data)), processCwd)
}

func TestParseEventWriteCandidateSources(t *testing.T) {
	process := filepath.Join(t.TempDir(), "proc")
	if err := os.MkdirAll(process, 0o755); err != nil {
		t.Fatal(err)
	}
	eventDir := t.TempDir()
	wt := t.TempDir()

	t.Run("shell git -C overlay is command source", func(t *testing.T) {
		raw := map[string]interface{}{
			"tool_name": "Bash",
			"cwd":       eventDir,
			"tool_input": map[string]interface{}{
				"command": "git -C " + wt + " mv rel-a rel-b",
			},
		}
		ev := parseEventJSON(t, raw, process)
		if !ev.CwdTrusted {
			t.Fatal("trusted event cwd")
		}
		if len(ev.Candidates) == 0 {
			t.Fatal("expected mv destination candidate")
		}
		var dest WriteCandidate
		for _, c := range ev.Candidates {
			if c.Path == "rel-b" {
				dest = c
			}
		}
		if dest.Path != "rel-b" {
			t.Fatalf("candidates = %+v, want rel-b", ev.Candidates)
		}
		if dest.Source != cwdSourceCommand || dest.Base != wt {
			t.Fatalf("rel-b = %+v, want source=command base=%s", dest, wt)
		}
	})

	t.Run("shell no changer uses event source when trusted", func(t *testing.T) {
		raw := map[string]interface{}{
			"tool_name": "Bash",
			"cwd":       eventDir,
			"tool_input": map[string]interface{}{
				"command": "echo x > rel",
			},
		}
		ev := parseEventJSON(t, raw, process)
		if len(ev.Candidates) != 1 || ev.Candidates[0].Path != "rel" {
			t.Fatalf("candidates = %+v", ev.Candidates)
		}
		c := ev.Candidates[0]
		if c.Source != cwdSourceEvent || c.Base != eventDir {
			t.Fatalf("rel = %+v, want source=event", c)
		}
	})

	t.Run("shell unrecoverable cd is none even if event trusted", func(t *testing.T) {
		raw := map[string]interface{}{
			"tool_name": "Bash",
			"cwd":       eventDir,
			"tool_input": map[string]interface{}{
				"command": `cd - && echo x > rel`,
			},
		}
		ev := parseEventJSON(t, raw, process)
		if !ev.CwdTrusted {
			t.Fatal("json cwd still trusted")
		}
		var rel WriteCandidate
		for _, c := range ev.Candidates {
			if c.Path == "rel" {
				rel = c
			}
		}
		if rel.Path != "rel" || rel.Source != cwdSourceNone {
			t.Fatalf("rel = %+v, want source=none", rel)
		}
	})

	t.Run("path trusted event source", func(t *testing.T) {
		raw := map[string]interface{}{
			"tool_name":  "Write",
			"cwd":        eventDir,
			"tool_input": map[string]interface{}{"file_path": "a.py"},
		}
		ev := parseEventJSON(t, raw, process)
		if ev.Mode != "path" || !ev.CwdTrusted {
			t.Fatalf("mode/trusted = %s %v", ev.Mode, ev.CwdTrusted)
		}
		if len(ev.Candidates) != 1 {
			t.Fatalf("candidates = %+v", ev.Candidates)
		}
		c := ev.Candidates[0]
		if c.Path != "a.py" || c.Source != cwdSourceEvent || c.Base != eventDir {
			t.Fatalf("path cand = %+v", c)
		}
	})

	t.Run("path missing cwd is none; Cwd still records fallback", func(t *testing.T) {
		raw := map[string]interface{}{
			"tool_name":  "Write",
			"tool_input": map[string]interface{}{"file_path": "a.py"},
		}
		ev := parseEventJSON(t, raw, process)
		if ev.CwdTrusted {
			t.Fatal("missing json cwd must not be trusted")
		}
		if ev.Cwd != process {
			t.Fatalf("Cwd = %q, want process fallback %q", ev.Cwd, process)
		}
		if ev.Candidates[0].Source != cwdSourceNone {
			t.Fatalf("path source = %+v, want none", ev.Candidates[0])
		}
	})

	t.Run("path absolute still classified with none source", func(t *testing.T) {
		abs := filepath.Join(eventDir, "abs.py")
		raw := map[string]interface{}{
			"tool_name":  "Write",
			"tool_input": map[string]interface{}{"file_path": abs},
		}
		ev := parseEventJSON(t, raw, process)
		if ev.Candidates[0].Path != abs {
			t.Fatalf("path = %+v", ev.Candidates[0])
		}
		if ev.Candidates[0].Source != cwdSourceNone {
			t.Fatalf("abs path source = %s, want none (untrusted event)", ev.Candidates[0].Source)
		}
	})

	t.Run("missing json cwd with git -C is still command source", func(t *testing.T) {
		raw := map[string]interface{}{
			"tool_name": "Bash",
			"tool_input": map[string]interface{}{
				"command": "git -C " + wt + " mv a b",
			},
		}
		ev := parseEventJSON(t, raw, process)
		if ev.CwdTrusted {
			t.Fatal("missing json cwd is untrusted")
		}
		if ev.Cwd != process {
			t.Fatalf("Cwd fallback = %q, want %q", ev.Cwd, process)
		}
		var b WriteCandidate
		for _, c := range ev.Candidates {
			if c.Path == "b" {
				b = c
			}
		}
		if b.Source != cwdSourceCommand || b.Base != wt {
			t.Fatalf("git -C dest = %+v, want command/%s", b, wt)
		}
	})
}

func TestParseEventExtractPass2OnceWithFinalS(t *testing.T) {
	process := t.TempDir()
	eventDir := t.TempDir()
	dirA := t.TempDir()
	raw := map[string]interface{}{
		"tool_name": "Bash",
		"cwd":       eventDir,
		"tool_input": map[string]interface{}{
			"command": "cd " + dirA + ` && python3 -c 'Path("rel").write_text("x")'`,
		},
	}
	ev := parseEventJSON(t, raw, process)
	var rel WriteCandidate
	n := 0
	for _, c := range ev.Candidates {
		if c.Path == "rel" {
			rel = c
			n++
		}
	}
	if n != 1 {
		t.Fatalf("extractPass2 must run once; rel count=%d candidates=%+v", n, ev.Candidates)
	}
	if rel.Source != cwdSourceCommand || rel.Base != dirA {
		t.Fatalf("pass2 rel = %+v, want command base=final S %s (not event cwd %s)", rel, dirA, eventDir)
	}
}

func TestParseEventQuotedRedirectsIgnoredAndUnquotedKept(t *testing.T) {
	process := t.TempDir()
	eventDir := t.TempDir()

	noWrite := []string{
		`grep '>' foo.go`,
		`rg '>>' catalog/`,
		`gh pr create --body '> summary'`,
		`echo \> foo.txt`,
		`rg '&>' foo.go`,
		`grep 'a && b' foo.go`,
	}
	for _, cmd := range noWrite {
		raw := map[string]interface{}{
			"tool_name":  "Bash",
			"cwd":        eventDir,
			"tool_input": map[string]interface{}{"command": cmd},
		}
		ev := parseEventJSON(t, raw, process)
		if len(ev.Candidates) != 0 {
			t.Fatalf("cmd %q produced false-positive candidates: %+v", cmd, ev.Candidates)
		}
	}

	realWrite := []struct {
		cmd, want string
	}{
		{`echo x > out.txt`, "out.txt"},
		{`echo x >"out.txt"`, "out.txt"},
		{`echo x 2>>"err.log"`, "err.log"},
		{`cmd &> both.log`, "both.log"},
	}
	for _, tc := range realWrite {
		raw := map[string]interface{}{
			"tool_name":  "Bash",
			"cwd":        eventDir,
			"tool_input": map[string]interface{}{"command": tc.cmd},
		}
		ev := parseEventJSON(t, raw, process)
		if len(ev.Candidates) != 1 || ev.Candidates[0].Path != tc.want {
			t.Fatalf("cmd %q: got %+v, want [%s]", tc.cmd, ev.Candidates, tc.want)
		}
	}
}

func TestParseEventReadOnlySearchSkipsPass2AndUsesSubcommandCwd(t *testing.T) {
	process := t.TempDir()
	eventDir := t.TempDir()
	dirA := t.TempDir()
	dirB := t.TempDir()

	noPass2 := []string{
		`rg 'open("a.txt", "w")' catalog/`,
		`grep 'Path("a.txt").write_text("x")' file.py`,
		`git grep 'fs.writeFile("a.js", x)'`,
		`git -C ` + dirA + ` grep 'File.write("a.rb", x)'`,
		`ag 'open("a.txt", "w")' src/`,
	}
	for _, cmd := range noPass2 {
		raw := map[string]interface{}{
			"tool_name":  "Bash",
			"cwd":        eventDir,
			"tool_input": map[string]interface{}{"command": cmd},
		}
		ev := parseEventJSON(t, raw, process)
		if len(ev.Candidates) != 0 {
			t.Fatalf("read-only search %q produced candidates: %+v", cmd, ev.Candidates)
		}
	}

	// Chained read-only search + real interpreter write: only real write extracted.
	chained := `rg 'open("a.txt", "w")' && python3 -c 'open("b.txt", "w")'`
	ev := parseEventJSON(t, map[string]interface{}{
		"tool_name":  "Bash",
		"cwd":        eventDir,
		"tool_input": map[string]interface{}{"command": chained},
	}, process)
	if len(ev.Candidates) != 1 || ev.Candidates[0].Path != "b.txt" {
		t.Fatalf("chained %q: got %+v, want [b.txt]", chained, ev.Candidates)
	}

	// Read-only search with real shell redirect still extracts redirect.
	redir := `rg 'open("a.txt", "w")' > out.txt`
	ev = parseEventJSON(t, map[string]interface{}{
		"tool_name":  "Bash",
		"cwd":        eventDir,
		"tool_input": map[string]interface{}{"command": redir},
	}, process)
	if len(ev.Candidates) != 1 || ev.Candidates[0].Path != "out.txt" {
		t.Fatalf("search+redirect %q: got %+v, want [out.txt]", redir, ev.Candidates)
	}

	// Each subcommand uses its own effective cwd (not only final cwd).
	multi := "cd " + dirA + "\npython3 -c 'Path(\"a.txt\").write_text(\"x\")'\ncd " + dirB + "\npython3 -c 'Path(\"b.txt\").write_text(\"x\")'"
	ev = parseEventJSON(t, map[string]interface{}{
		"tool_name":  "Bash",
		"cwd":        eventDir,
		"tool_input": map[string]interface{}{"command": multi},
	}, process)
	if len(ev.Candidates) != 2 {
		t.Fatalf("multiline pass2: got %+v, want 2 candidates", ev.Candidates)
	}
	if ev.Candidates[0].Path != "a.txt" || ev.Candidates[0].Base != dirA || ev.Candidates[0].Source != cwdSourceCommand {
		t.Fatalf("cand[0] = %+v, want a.txt base=%s source=command", ev.Candidates[0], dirA)
	}
	if ev.Candidates[1].Path != "b.txt" || ev.Candidates[1].Base != dirB || ev.Candidates[1].Source != cwdSourceCommand {
		t.Fatalf("cand[1] = %+v, want b.txt base=%s source=command", ev.Candidates[1], dirB)
	}

	// Heredoc body lines preserve quotes for extractPass2 and inherit prior cd.
	heredoc := "cd " + dirA + "\npython3 <<'PY'\nfrom pathlib import Path\nPath('gen.py').write_text('x')\nPY"
	ev = parseEventJSON(t, map[string]interface{}{
		"tool_name":  "Bash",
		"cwd":        eventDir,
		"tool_input": map[string]interface{}{"command": heredoc},
	}, process)
	if len(ev.Candidates) != 1 || ev.Candidates[0].Path != "gen.py" || ev.Candidates[0].Base != dirA {
		t.Fatalf("heredoc pass2: got %+v, want [gen.py base=%s]", ev.Candidates, dirA)
	}
}

func TestParseEventQuotedSeparatorsDoNotResetCommandPosition(t *testing.T) {
	process := t.TempDir()
	eventDir := t.TempDir()

	noWrite := []string{
		`grep '&&' cp file.go`,
		`echo ';' tee out.log`,
		`rg '|' sed -i foo.go`,
		`grep ';' git mv a b`,
		`rg '||' mv src dst`,
	}
	for _, cmd := range noWrite {
		ev := parseEventJSON(t, map[string]interface{}{
			"tool_name":  "Bash",
			"cwd":        eventDir,
			"tool_input": map[string]interface{}{"command": cmd},
		}, process)
		if len(ev.Candidates) != 0 {
			t.Fatalf("quoted separator cmd %q produced false-positive candidates: %+v", cmd, ev.Candidates)
		}
	}
}

func TestParseEventSameRelativePathInDifferentCwdsNotDropped(t *testing.T) {
	process := t.TempDir()
	eventDir := t.TempDir()
	dirA := t.TempDir()
	dirB := t.TempDir()

	cmd := "cd " + dirA + "\necho x > out.txt\ncd " + dirB + "\necho y > out.txt"
	ev := parseEventJSON(t, map[string]interface{}{
		"tool_name":  "Bash",
		"cwd":        eventDir,
		"tool_input": map[string]interface{}{"command": cmd},
	}, process)
	if len(ev.Candidates) != 2 {
		t.Fatalf("same relative path across two cwds: got %+v, want 2 candidates", ev.Candidates)
	}
	if ev.Candidates[0].Path != "out.txt" || ev.Candidates[0].Base != dirA {
		t.Fatalf("cand[0] = %+v, want out.txt base=%s", ev.Candidates[0], dirA)
	}
	if ev.Candidates[1].Path != "out.txt" || ev.Candidates[1].Base != dirB {
		t.Fatalf("cand[1] = %+v, want out.txt base=%s", ev.Candidates[1], dirB)
	}
}

func TestParseEventUnquotedRedirectAfterQuoteInSameToken(t *testing.T) {
	process := t.TempDir()
	eventDir := t.TempDir()

	cases := []struct {
		cmd  string
		want []string
	}{
		// Non-numeric / quoted prefixes before unquoted >
		{`echo ''>out.txt`, []string{"out.txt"}},
		{`echo "1">out.txt`, []string{"out.txt"}},
		{`foo'bar'>out`, []string{"out"}},
		{`echo 'a'>out.txt`, []string{"out.txt"}},
		// Quoted > before real unquoted > in the same token
		{`echo "1>/tmp/fake">README.md`, []string{"README.md"}},
		{`echo '1>/tmp/fake'>>README.md`, []string{"README.md"}},
		// Chained redirects in the same token and adjacent >>
		{`a>b>c`, []string{"b", "c"}},
		{`a>>b`, []string{"b"}},
		{`echo x &>file`, []string{"file"}},
		{`echo x &>>file`, []string{"file"}},
		{`echo x &> file`, []string{"file"}},
		{`echo x &>> file`, []string{"file"}},
		// Operator at end of token takes next token
		{`echo 'a'> out.txt`, []string{"out.txt"}},
		{`echo x > target`, []string{"target"}},
		// Quoted/escaped > without real redirect -> 0 candidates
		{`echo 'a>b'`, nil},
		{`echo a\>b`, nil},
		// FD duplication ignored
		{`echo x 2>&1`, nil},
		{`echo x >&2`, nil},
		{`echo x >&-`, nil},
		{`echo x 2>&1 > out.txt`, []string{"out.txt"}},
	}
	for _, tc := range cases {
		ev := parseEventJSON(t, map[string]interface{}{
			"tool_name":  "Bash",
			"cwd":        eventDir,
			"tool_input": map[string]interface{}{"command": tc.cmd},
		}, process)
		var got []string
		for _, c := range ev.Candidates {
			got = append(got, c.Path)
		}
		if !equalStrings(got, tc.want) {
			t.Fatalf("cmd %q: got %#v, want %#v", tc.cmd, got, tc.want)
		}
	}
}

func TestParseEventNoclobberRedirectOperator(t *testing.T) {
	process := t.TempDir()
	eventDir := t.TempDir()

	cases := []struct {
		cmd  string
		want []string
	}{
		{`echo x >| target`, []string{"target"}},
		{`echo x 1>| target`, []string{"target"}},
		{`echo x >|target`, []string{"target"}},
		{`foo'bar'>|out`, []string{"out"}},
		// Quoted pipe after > is a literal filename "|", not noclobber >|
		{`echo x >'|'`, []string{"|"}},
		{`echo x >'|' /tmp/outside.txt`, []string{"|"}},
		{`echo x >"|" /tmp/outside.txt`, []string{"|"}},
		{`echo x >\| /tmp/outside.txt`, []string{"|"}},
	}
	for _, tc := range cases {
		ev := parseEventJSON(t, map[string]interface{}{
			"tool_name":  "Bash",
			"cwd":        eventDir,
			"tool_input": map[string]interface{}{"command": tc.cmd},
		}, process)
		var got []string
		for _, c := range ev.Candidates {
			got = append(got, c.Path)
		}
		if !equalStrings(got, tc.want) {
			t.Fatalf("cmd %q: got %#v, want %#v", tc.cmd, got, tc.want)
		}
	}
}

func TestParseEventAttachedOperators(t *testing.T) {
	process := t.TempDir()
	eventDir := t.TempDir()

	cases := []struct {
		name string
		cmd  string
		want []string
	}{
		{"rg semicolon attached python", `rg foo;python3 -c 'open("README.md","w").write("x")'`, []string{"README.md"}},
		{"rg and-and attached cp", `rg foo&&cp a README.md`, []string{"README.md"}},
		{"grep or-or attached tee", `grep x f||tee README.md`, []string{"README.md"}},
		{"rg pipe attached tee", `rg foo|tee README.md`, []string{"README.md"}},
		{"rg pipe-amp attached tee", `rg foo|&tee README.md`, []string{"README.md"}},
		{"rg amp attached cp", `rg foo&cp a README.md`, []string{"README.md"}},
		{"rg semicolon attached sed -i", `rg foo;sed -i 's/a/b/' README.md`, []string{"README.md"}},
		{"redirect semicolon attached", `echo x >out.txt;echo y >other.txt`, []string{"out.txt", "other.txt"}},
		{"redirect adjacent semicolon", `a>b;c>d`, []string{"b", "d"}},
		// Quoted / escaped operators remain literal arguments to read-only commands
		{"rg single-quoted semicolon", `rg 'foo;cp a README.md'`, nil},
		{"rg single-quoted python", `rg 'foo;open("README.md","w").write("x")' file`, nil},
		{"grep double-quoted and-and", `grep "a&&tee README.md" file`, nil},
		{"rg escaped semicolon", `rg foo\;cp a README.md`, nil},
		{"rg escaped semicolon python", `rg foo\;python3 -c 'open("README.md","w").write("x")'`, nil},
		// Existing redirect operators stay intact
		{"noclobber attached", `echo x >|target`, []string{"target"}},
		{"combined redirect &>", `cmd &>both.log`, []string{"both.log"}},
		{"combined append &>>", `cmd &>>both.log`, []string{"both.log"}},
		{"fd dup 2>&1", `echo x 2>&1`, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ev := parseEventJSON(t, map[string]interface{}{
				"tool_name":  "Bash",
				"cwd":        eventDir,
				"tool_input": map[string]interface{}{"command": tc.cmd},
			}, process)
			var got []string
			for _, c := range ev.Candidates {
				got = append(got, c.Path)
			}
			if !equalStrings(got, tc.want) {
				t.Fatalf("cmd %q: got %#v, want %#v", tc.cmd, got, tc.want)
			}
		})
	}
}

func TestParseEventMultilineHeredocPass2(t *testing.T) {
	process := t.TempDir()
	eventDir := t.TempDir()
	dirA := t.TempDir()

	cases := []struct {
		name string
		cmd  string
		want []string
		base string
	}{
		{
			name: "python multiline open",
			cmd:  "python3 - <<'EOF'\nopen(\n  \"README.md\",\n  \"w\"\n).write(\"x\")\nEOF",
			want: []string{"README.md"},
		},
		{
			name: "python multiline Path write_text with apostrophe comment",
			cmd:  "python3 - <<'EOF'\n# don't break on apostrophe\nfrom pathlib import Path\nPath(\n  \"README.md\"\n).write_text(\"x\")\nEOF",
			want: []string{"README.md"},
		},
		{
			name: "node multiline writeFileSync with tab-stripped heredoc",
			cmd:  "node - <<-EOF\nconst fs = require('fs');\nfs.writeFileSync(\n  'README.md',\n  'x'\n);\n\tEOF",
			want: []string{"README.md"},
		},
		{
			name: "ruby multiline File.write",
			cmd:  "ruby - <<\"EOF\"\nFile.write(\n  'README.md',\n  'x'\n)\nEOF",
			want: []string{"README.md"},
		},
		{
			name: "rg then multiline heredoc skips rg only",
			cmd:  "rg 'open(\"ignored.txt\",\"w\")' file.py\npython3 - <<'EOF'\nopen(\n  \"README.md\",\n  \"w\"\n).write(\"x\")\nEOF",
			want: []string{"README.md"},
		},
		{
			name: "newline outside heredoc still splits segments",
			cmd:  "rg foo\ncp a README.md",
			want: []string{"README.md"},
		},
		{
			name: "cd before multiline heredoc preserves command base",
			cmd:  "cd " + dirA + " && python3 - <<'EOF'\nopen(\n  \"rel.txt\",\n  \"w\"\n).write(\"x\")\nEOF",
			want: []string{"rel.txt"},
			base: dirA,
		},
		{
			name: "read-only multiline heredoc allows",
			cmd:  "python3 - <<'EOF'\nopen(\n  \"README.md\",\n  \"r\"\n).read()\nEOF",
			want: nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ev := parseEventJSON(t, map[string]interface{}{
				"tool_name":  "Bash",
				"cwd":        eventDir,
				"tool_input": map[string]interface{}{"command": tc.cmd},
			}, process)
			var got []string
			for _, c := range ev.Candidates {
				got = append(got, c.Path)
			}
			if !equalStrings(got, tc.want) {
				t.Fatalf("cmd %q: got %#v, want %#v", tc.cmd, got, tc.want)
			}
			if tc.base != "" && (len(ev.Candidates) == 0 || ev.Candidates[0].Base != tc.base || ev.Candidates[0].Source != cwdSourceCommand) {
				t.Fatalf("cand[0] = %+v, want base=%s source=command", ev.Candidates, tc.base)
			}
		})
	}
}

func TestParseEventShellHeredocExec(t *testing.T) {
	process := t.TempDir()
	eventDir := t.TempDir()
	wt := t.TempDir()

	cases := []struct {
		name     string
		cmd      string
		want     []string
		wantBase string
		wantSrc  cwdSource
	}{
		{
			name: "bash heredoc cp",
			cmd:  "bash <<EOF\ncp src README.md\nEOF",
			want: []string{"README.md"},
		},
		{
			name: "sh single-quoted heredoc redirect",
			cmd:  "sh <<'EOF'\necho x > README.md\nEOF",
			want: []string{"README.md"},
		},
		{
			name: "bash -euo pipefail spaced heredoc sed -i",
			cmd:  "bash -euo pipefail << EOF\nsed -i 's/a/b/' README.md\nEOF",
			want: []string{"README.md"},
		},
		{
			name: "sh tab-stripped heredoc tee",
			cmd:  "sh <<-EOF\n\ttee README.md\n\tEOF",
			want: []string{"README.md"},
		},
		{
			name: "sudo -E bash -s arg1 heredoc mv",
			cmd:  "sudo -E bash -s arg1 <<EOF\nmv a README.md\nEOF",
			want: []string{"README.md"},
		},
		{
			name: "env -i sh -e heredoc cp",
			cmd:  "env -i sh -e <<'EOF'\ncp src README.md\nEOF",
			want: []string{"README.md"},
		},
		{
			name: "leading redirect before bash heredoc",
			cmd:  "2>/dev/null bash <<EOF\ncp src README.md\nEOF",
			want: []string{"README.md"},
		},
		{
			name: "if then sh heredoc",
			cmd:  "if true; then sh <<EOF; fi\ncp src README.md\nEOF",
			want: []string{"README.md"},
		},
		{
			name: "bash double-dash heredoc",
			cmd:  "bash -- <<EOF\ncp src README.md\nEOF",
			want: []string{"README.md"},
		},
		{
			name: "bash attached heredoc",
			cmd:  "bash<<EOF\ncp src README.md\nEOF",
			want: []string{"README.md"},
		},
		{
			name: "sh attached single-quoted heredoc",
			cmd:  "sh<<'EOF'\necho x > README.md\nEOF",
			want: []string{"README.md"},
		},
		{
			name: "bash -e attached heredoc",
			cmd:  "bash -e<<doc\ncp src README.md\ndoc",
			want: []string{"README.md"},
		},
		{
			name:     "cd wt before bash heredoc inherits wt base",
			cmd:      "cd " + wt + " && bash <<EOF\ncp src README.md\nEOF",
			want:     []string{"README.md"},
			wantBase: wt,
			wantSrc:  cwdSourceCommand,
		},
		{
			name:     "cd inside bash heredoc updates base",
			cmd:      "cd " + wt + " && bash <<EOF\ncd " + eventDir + " && cp src README.md\nEOF",
			want:     []string{"README.md"},
			wantBase: eventDir,
			wantSrc:  cwdSourceCommand,
		},
		// Negatives
		{
			name: "cat heredoc ignored",
			cmd:  "cat <<EOF\ncp src README.md\n> README.md\nEOF",
			want: nil,
		},
		{
			name: "cat heredoc outside redirect only extracts header redirect",
			cmd:  "cat <<EOF > /tmp/outside.txt\ncp src README.md\n> README.md\nEOF",
			want: []string{"/tmp/outside.txt"},
		},
		{
			name: "cat heredoc repo redirect extracts header redirect",
			cmd:  "cat <<EOF > README.md\nhello\nEOF",
			want: []string{"README.md"},
		},
		{
			name: "bash -c does not execute stdin heredoc",
			cmd:  "bash -c 'echo ok' <<EOF\ncp src README.md\nEOF",
			want: nil,
		},
		{
			name: "bash -ec does not execute stdin heredoc",
			cmd:  "bash -ec 'echo ok' <<EOF\ncp src README.md\nEOF",
			want: nil,
		},
		{
			name: "bash script.sh does not execute stdin heredoc",
			cmd:  "bash script.sh <<EOF\ncp src README.md\nEOF",
			want: nil,
		},
		{
			name: "bash -- script.sh does not execute stdin heredoc",
			cmd:  "bash -- script.sh <<EOF\ncp src README.md\nEOF",
			want: nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ev := parseEventJSON(t, map[string]interface{}{
				"tool_name":  "Bash",
				"cwd":        eventDir,
				"tool_input": map[string]interface{}{"command": tc.cmd},
			}, process)
			var got []string
			for _, c := range ev.Candidates {
				got = append(got, c.Path)
			}
			if !equalStrings(got, tc.want) {
				t.Fatalf("cmd %q: got %#v, want %#v", tc.cmd, got, tc.want)
			}
			if tc.wantBase != "" {
				if len(ev.Candidates) == 0 || ev.Candidates[0].Base != tc.wantBase || ev.Candidates[0].Source != tc.wantSrc {
					t.Fatalf("cand[0] = %+v, want base=%s src=%s", ev.Candidates, tc.wantBase, tc.wantSrc)
				}
			}
		})
	}
}

func TestParseEventAttachedOutputRedirects(t *testing.T) {
	process := t.TempDir()
	eventDir := t.TempDir()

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
		{"cp arg >", `cp src README.md>/dev/null`, []string{"README.md"}},
		{"bash > heredoc", "bash>/dev/null <<EOF\ncp src README.md\nEOF", []string{"README.md"}},
		{"2>/dev/null cp", `2>/dev/null cp src README.md`, []string{"README.md"}},
		{"echo '&'>README.md", `echo '&'>README.md`, []string{"README.md"}},
		{"echo \"2\">/dev/null", `echo "2">/dev/null`, nil},
		{"'tee>/dev/null' README.md", `'tee>/dev/null' README.md`, nil},
		{"echo 'tee>/dev/null' README.md", `echo 'tee>/dev/null' README.md`, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ev := parseEventJSON(t, map[string]interface{}{
				"tool_name":  "Bash",
				"cwd":        eventDir,
				"tool_input": map[string]interface{}{"command": tc.cmd},
			}, process)
			var got []string
			for _, c := range ev.Candidates {
				got = append(got, c.Path)
			}
			if !equalStrings(got, tc.want) {
				t.Fatalf("cmd %q: got %#v, want %#v", tc.cmd, got, tc.want)
			}
		})
	}
}
