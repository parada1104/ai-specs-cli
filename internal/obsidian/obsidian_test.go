package obsidian

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func findHost(goos, onPath string, exists ...string) Host {
	return Host{
		GOOS: goos,
		Home: "/home/u",
		Look: func(string) (string, error) {
			if onPath == "" {
				return "", exec.ErrNotFound
			}
			return onPath, nil
		},
		Exists: func(path string) bool {
			for _, p := range exists {
				if filepath.FromSlash(p) == path {
					return true
				}
			}
			return false
		},
	}
}

func TestFindTellsTheCausesApart(t *testing.T) {
	const mac = "/Applications/Obsidian.app/Contents/MacOS"
	for _, tc := range []struct {
		name   string
		host   Host
		binary string
		onPath bool
		state  State
	}{
		{name: "mac: no app", host: findHost("darwin", ""), state: AppMissing},
		{name: "mac: app too old", host: findHost("darwin", "", mac), state: AppWithoutCLI},
		{name: "mac: not registered", host: findHost("darwin", "", mac, mac+"/obsidian-cli"), binary: mac + "/obsidian-cli"},
		{name: "mac: registered", host: findHost("darwin", "/usr/local/bin/obsidian"), binary: "/usr/local/bin/obsidian", onPath: true},
		{name: "mac: old PATH entry inside the app", host: findHost("darwin", mac+"/obsidian", mac, mac+"/obsidian-cli"),
			binary: mac + "/obsidian-cli", onPath: true},
		{name: "mac: old PATH entry, app without the CLI", host: findHost("darwin", mac+"/obsidian", mac), state: AppWithoutCLI},
		{name: "linux: no app", host: findHost("linux", ""), state: AppMissing},
		{name: "linux: settings only", host: findHost("linux", "", "/home/u/.config/obsidian"), state: CLIOff},
		{name: "linux: copied command", host: findHost("linux", "", "/home/u/.local/bin/obsidian"), binary: "/home/u/.local/bin/obsidian"},
		{name: "linux: desktop binary on PATH, console command beside it",
			host:   findHost("linux", "/opt/Obsidian/obsidian", "/opt/Obsidian/obsidian-cli", "/opt/Obsidian/resources/obsidian.asar"),
			binary: "/opt/Obsidian/obsidian-cli", onPath: true},
		{name: "linux: an unrelated obsidian-cli beside the command is not used",
			host:   findHost("linux", "/home/u/.local/bin/obsidian", "/home/u/.local/bin/obsidian-cli"),
			binary: "/home/u/.local/bin/obsidian", onPath: true},
		{name: "linux: desktop binary alone would start the app",
			host: findHost("linux", "/opt/Obsidian/obsidian", "/opt/Obsidian/resources/obsidian.asar"), state: AppWithoutCLI},
	} {
		t.Run(tc.name, func(t *testing.T) {
			binary, onPath, problem := tc.host.Find()
			state := State("")
			if problem != nil {
				state = problem.State
				if problem.Message == "" || problem.Next == "" {
					t.Errorf("problem lacks its explanation: %+v", problem)
				}
			}
			if binary != filepath.FromSlash(tc.binary) || onPath != tc.onPath || state != tc.state {
				t.Errorf("Find = %q, %v, %q; want %q, %v, %q", binary, onPath, state, tc.binary, tc.onPath, tc.state)
			}
		})
	}
}

// fakeApp answers like Obsidian 1.15.1 did in a container: failures come as text
// with exit status 0.
type fakeApp struct {
	t      *testing.T
	dir    string
	vaults []string
	reply  func(args []string) (string, bool)
	calls  [][]string
}

func (f *fakeApp) client() *Client {
	h := findHost("linux", "/usr/bin/obsidian")
	h.Run = func(_ time.Duration, _ string, args ...string) (string, error) {
		f.calls = append(f.calls, args)
		if f.reply != nil {
			if out, ok := f.reply(args); ok {
				return out, nil
			}
		}
		if args[0] == "vaults" {
			return strings.Join(f.vaults, "\n") + "\n", nil
		}
		name, ok := strings.CutPrefix(args[0], "vault=")
		if !ok {
			f.t.Errorf("vault= is not first: %v", args)
		}
		found := false
		for _, v := range f.vaults {
			found = found || v == name
		}
		if !found {
			return "Vault not found.\n", nil
		}
		param := func(key string) string {
			for _, a := range args {
				if v, ok := strings.CutPrefix(a, key+"="); ok {
					return v
				}
			}
			return ""
		}
		switch args[1] {
		case "vault":
			return f.dir + "\n", nil
		case "create":
			target := filepath.Join(f.dir, param("path"))
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				f.t.Fatal(err)
			}
			body := strings.NewReplacer(`\n`, "\n", `\t`, "\t").Replace(param("content"))
			if err := os.WriteFile(target, []byte(body), 0o644); err != nil {
				f.t.Fatal(err)
			}
			return "Created: " + param("path") + "\n", nil
		case "read":
			raw, err := os.ReadFile(filepath.Join(f.dir, param("path")))
			if err != nil {
				return "Error: File \"" + param("path") + "\" not found.\n", nil
			}
			return string(raw), nil
		}
		return "Error: Command \"" + args[1] + "\" not found.\n", nil
	}
	c, problem := h.Connect()
	if problem != nil {
		f.t.Fatal(problem)
	}
	return c
}

func newFakeApp(t *testing.T) *fakeApp {
	t.Helper()
	openRetryDelay = time.Millisecond
	return &fakeApp{t: t, dir: t.TempDir(), vaults: []string{"Demo"}}
}

func (f *fakeApp) folder() *Folder {
	f.t.Helper()
	v, err := f.client().Open("Demo")
	if err != nil {
		f.t.Fatal(err)
	}
	return v.Folder("work/app")
}

func wantProblem(t *testing.T, err error, state State) *Problem {
	t.Helper()
	var p *Problem
	if !errors.As(err, &p) || p.State != state {
		t.Fatalf("error = %v, want state %s", err, state)
	}
	return p
}

func TestOpenReportsEachLiveCause(t *testing.T) {
	for _, tc := range []struct {
		name, vault string
		vaults      []string
		reply       string
		state       State
		mentions    string
	}{
		{name: "closed", vault: "Demo", reply: "The CLI is unable to find Obsidian. Please make sure Obsidian is running and try again.", state: AppNotRunning},
		{name: "off", vault: "Demo", reply: "Command line interface is not enabled. Please turn it on in Settings > General > Advanced.", state: CLIOff},
		{name: "unknown vault", vault: "Other", vaults: []string{"Demo", "Second"}, state: VaultNotFound, mentions: "Demo, Second"},
		{name: "several vaults, none chosen", vaults: []string{"Demo", "Second"}, state: VaultUnset, mentions: "Demo, Second"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeApp(t)
			if tc.vaults != nil {
				f.vaults = tc.vaults
			}
			if tc.reply != "" {
				f.reply = func([]string) (string, bool) { return tc.reply, true }
			}
			_, err := f.client().Open(tc.vault)
			if p := wantProblem(t, err, tc.state); !strings.Contains(p.Message, tc.mentions) {
				t.Errorf("message %q does not mention %q", p.Message, tc.mentions)
			}
		})
	}
}

func TestOpenTimeoutIsItsOwnCause(t *testing.T) {
	c := newFakeApp(t).client()
	c.host.Run = func(time.Duration, string, ...string) (string, error) { return "", context.DeadlineExceeded }
	_, err := c.Open("Demo")
	wantProblem(t, err, NotResponding)
}

func TestOpenUsesTheOnlyVaultAndWaitsForItToLoad(t *testing.T) {
	f := newFakeApp(t)
	failures := 2
	f.reply = func(args []string) (string, bool) {
		if len(args) > 1 && args[1] == "vault" && failures > 0 {
			failures--
			return "Error: Command \"vault\" not found. Did you mean: daily?", true
		}
		return "", false
	}
	v, err := f.client().Open("")
	if err != nil || v.Name != "Demo" || v.Dir != f.dir {
		t.Fatalf("Open = %+v, %v", v, err)
	}
}

func TestCreateStoresTheExactText(t *testing.T) {
	for name, body := range map[string]string{
		"plain":     "# Title\n\n- a \"quoted\" línea\n",
		"sequences": "C:\\new\\table and \\nabla \\theta\n",
		"large":     strings.Repeat("0123456789abcdef\n", 10000),
	} {
		t.Run(name, func(t *testing.T) {
			f := newFakeApp(t)
			rel, err := f.folder().Create("decisiones/v1.2", []byte(body))
			if err != nil || rel != "decisiones/v1.2.md" {
				t.Fatalf("Create = %q, %v", rel, err)
			}
			got, err := os.ReadFile(filepath.Join(f.dir, "work", "app", "decisiones", "v1.2.md"))
			if err != nil || string(got) != body {
				t.Errorf("stored text differs (%d bytes, want %d; %v)", len(got), len(body), err)
			}
			read, err := f.folder().Read(rel)
			if err != nil || read != body {
				t.Errorf("Read returned %d bytes, %v", len(read), err)
			}
		})
	}
}

func TestCreateNeverReplacesOrDuplicates(t *testing.T) {
	f := newFakeApp(t)
	folder := f.folder()
	if _, err := folder.Create("a", []byte("one\n")); err != nil {
		t.Fatal(err)
	}
	calls := len(f.calls)
	if _, err := folder.Create("a.md", []byte("two\n")); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Errorf("error = %v, want already exists", err)
	}
	if len(f.calls) != calls {
		t.Errorf("Obsidian was asked to create over an existing note: %v", f.calls[calls:])
	}

	// A note that appears between the check and the create: Obsidian numbers ours.
	f.reply = func(args []string) (string, bool) {
		if args[1] != "create" {
			return "", false
		}
		for _, n := range []string{"b.md", "b 1.md"} {
			if err := os.WriteFile(filepath.Join(f.dir, "work", "app", n), []byte(n), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return "Created: work/app/b 1.md\n", true
	}
	if _, err := folder.Create("b", []byte("mine\n")); err == nil || !strings.Contains(err.Error(), "b 1.md") {
		t.Errorf("error = %v, want the name Obsidian used", err)
	}
	if got, _ := os.ReadFile(filepath.Join(f.dir, "work", "app", "b.md")); string(got) != "b.md" {
		t.Errorf("the other note was overwritten: %q", got)
	}

	// A note deleted on disk a moment ago: Obsidian still counts it.
	f.reply = func(args []string) (string, bool) {
		if args[1] != "create" {
			return "", false
		}
		if err := os.WriteFile(filepath.Join(f.dir, "work", "app", "c 1.md"), []byte("mine\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return "Created: work/app/c 1.md\n", true
	}
	if _, err := folder.Create("c", []byte("mine\n")); err == nil || !strings.Contains(err.Error(), "stored yours as work/app/c 1.md") {
		t.Errorf("error = %v, want where the text is", err)
	}
}

func TestPathsStayInTheProjectFolder(t *testing.T) {
	f := newFakeApp(t)
	if err := os.MkdirAll(filepath.Join(f.dir, "work", "app"), 0o755); err != nil {
		t.Fatal(err)
	}
	private := filepath.Join(f.dir, "private")
	if err := os.MkdirAll(private, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(private, "x.md"), []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(private, filepath.Join(f.dir, "work", "app", "link")); err != nil {
		t.Fatal(err)
	}
	folder := f.folder()
	calls := len(f.calls)
	for _, name := range []string{"../../private/x", "/private/x", "~/x", "a/../../../private/x", "link/x", "link/new/y", "", ".", `..\x`} {
		if _, err := folder.Read(name); err == nil {
			t.Errorf("Read(%q) was accepted", name)
		}
		if _, err := folder.Create(name, []byte("x")); err == nil {
			t.Errorf("Create(%q) was accepted", name)
		}
	}
	if _, err := folder.List("../.."); err == nil {
		t.Error("List outside the folder was accepted")
	}
	if len(f.calls) != calls {
		t.Errorf("a refused path reached Obsidian: %v", f.calls[calls:])
	}
}

func TestSearchAndListReturnRelativePathsAndReportErrors(t *testing.T) {
	f := newFakeApp(t)
	answer := ""
	f.reply = func(args []string) (string, bool) {
		return answer, args[1] == "search:context" || args[1] == "files"
	}
	folder := f.folder()
	answer = "work/app/a.md:3: hit\nwork/app/sub/b.md:1: hit\n"
	lines, err := folder.Search("hit", 5)
	if err != nil || strings.Join(lines, "|") != "a.md:3: hit|sub/b.md:1: hit" {
		t.Errorf("Search = %q, %v", lines, err)
	}
	if got := strings.Join(f.calls[len(f.calls)-1], " "); got != "vault=Demo search:context query=hit path=work/app limit=5" {
		t.Errorf("command = %q", got)
	}
	// One line per match, as Obsidian 1.15.1 printed it; the last two are different
	// lines with the same text.
	answer = "work/app/a.md:2: alfa y beta\nwork/app/a.md:2: alfa y beta\nwork/app/a.md:6: igual\nwork/app/a.md:7: igual\n"
	lines, err = folder.Search("alfa beta", 0)
	if err != nil || strings.Join(lines, "|") != "a.md:2: alfa y beta|a.md:6: igual|a.md:7: igual" {
		t.Errorf("Search with two matches on a line = %q, %v", lines, err)
	}
	answer = "No matches found.\n"
	if lines, err := folder.Search("nothing", 0); err != nil || len(lines) != 0 {
		t.Errorf("no matches = %q, %v", lines, err)
	}
	answer = "Error: Invalid search query.\n"
	if _, err := folder.Search("(", 0); err == nil {
		t.Error("an error printed with exit status 0 was taken as success")
	}
	answer = "work/app/a.md\n"
	if lines, err := folder.List(""); err != nil || strings.Join(lines, "|") != "a.md" {
		t.Errorf("List = %q, %v", lines, err)
	}
}

func TestReadDoesNotMistakeANoteForAnError(t *testing.T) {
	f := newFakeApp(t)
	folder := f.folder()
	if _, err := folder.Create("log", []byte("Error: this is what the build said\n")); err != nil {
		t.Fatal(err)
	}
	if text, err := folder.Read("log"); err != nil || !strings.HasPrefix(text, "Error: this") {
		t.Errorf("Read = %q, %v", text, err)
	}
	if _, err := folder.Read("missing"); err == nil {
		t.Error("a missing note was read")
	}
}

func TestCleanFolder(t *testing.T) {
	for in, want := range map[string]string{"work/app": "work/app", " work//app/ ": "work/app", "": "", "/abs": "", "../x": "", ".": "", "a/../..": ""} {
		got, err := CleanFolder(in)
		if got != want || (want == "") != (err != nil) {
			t.Errorf("CleanFolder(%q) = %q, %v; want %q", in, got, err, want)
		}
		if err != nil {
			wantProblem(t, err, FolderUnset)
		}
	}
}

func TestVaultNameIsSharedByWorktreesAndInvisibleToGit(t *testing.T) {
	root := t.TempDir()
	git := func(dir string, args ...string) string {
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	main, tree := filepath.Join(root, "main"), filepath.Join(root, "tree")
	git(root, "init", "-q", main)
	git(main, "commit", "-q", "--allow-empty", "-m", "x")
	git(main, "worktree", "add", "-q", tree)
	if err := SaveVaultName(main, "Mi Vault"); err != nil {
		t.Fatal(err)
	}
	if got, err := VaultName(tree); err != nil || got != "Mi Vault" {
		t.Errorf("worktree sees %q, %v", got, err)
	}
	if status := git(main, "status", "--porcelain", "--ignored"); status != "" {
		t.Errorf("git sees the personal setting: %s", status)
	}

	plain := t.TempDir()
	if err := SaveVaultName(plain, "Otro"); err != nil {
		t.Fatal(err)
	}
	if got, err := VaultName(plain); err != nil || got != "Otro" {
		t.Errorf("outside git = %q, %v", got, err)
	}
	if err := SaveVaultName(plain, "  "); err == nil {
		t.Error("an empty name was stored")
	}
}
