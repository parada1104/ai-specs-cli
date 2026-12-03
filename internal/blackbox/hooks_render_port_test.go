// Ported from tests/test_hooks_render.py: the cases no Go test already pins
// (see the slice 10D case map). The cases a Go test does pin were deleted with
// the Python file: the per-harness shim, wrapper and settings text is held byte
// for byte by TestHooksRenderDifferential (internal/sync/hooksrender_test.go).
//
// The Node process-boundary cases run the real `node` against the generated
// adapters through tests/fixtures/workspace-context/*.mjs, read from that path.
package blackbox

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/toml"
)

const (
	hookPortRecipe     = "hookbb-shell"
	hookPortHookID     = "shell-gate"
	hookPortScriptRel  = "hooks/gate.sh"
	hookPortScriptBody = "#!/usr/bin/env bash\n# launcher marker\nexit 0\n"
	hookPortComplete   = "\n✓ ai-specs sync complete\n"
	hookPortMCPDemo    = "\n[mcp.demo]\ncommand = 'echo'\n"
	hookPortCodexBegin = "# managed-by: ai-specs (do not remove block): MCP servers\n"
	hookPortCodexEnd   = "# end managed-by: ai-specs: MCP servers\n"
)

type hookPortEnv struct {
	t                *testing.T
	base, home, root string
	recipe, hook     string
}

func hookPortNew(t *testing.T) *hookPortEnv {
	t.Helper()
	base := TempDir(t)
	e := &hookPortEnv{t: t, base: base, home: isolatedHomeIn(t, base, true), root: filepath.Join(base, "proj")}
	mustMkdir(t, filepath.Join(e.root, "ai-specs", "skills"))
	mustMkdir(t, filepath.Join(e.root, "ai-specs", "commands"))
	return e
}

func (e *hookPortEnv) path(rel string) string { return filepath.Join(e.root, filepath.FromSlash(rel)) }

func (e *hookPortEnv) scriptPath() string {
	return "ai-specs/recipes/" + e.recipe + "/" + hookPortScriptRel
}

func (e *hookPortEnv) shimBase() string { return e.recipe + "-" + e.hook }

// seed stages one hook-declaring catalog recipe into the isolated home.
func (e *hookPortEnv) seed(recipe, hook, event, matcher string) {
	e.t.Helper()
	toml := fmt.Sprintf("[recipe]\nid = %q\nname = %q\ndescription = \"test recipe %s\"\nversion = \"1.0.0\"\n\n"+
		"[[provides.hooks]]\nid = %q\nevent = %q\nscript = %q\nmatcher = %q\nblocking = true\ndescription = \"test hook %s\"\n",
		recipe, recipe, recipe, hook, event, hookPortScriptRel, matcher, hook)
	rdir := PopulateCatalog(e.t, e.home, recipe, toml)
	WriteFile(e.t, filepath.Join(rdir, filepath.FromSlash(hookPortScriptRel)), hookPortScriptBody)
	e.recipe, e.hook = recipe, hook
}

func (e *hookPortEnv) manifest(agents ...string) {
	e.t.Helper()
	enabled := "'" + strings.Join(agents, "', '") + "'"
	e.writeManifest("[project]\nname = 'hookbb'\n\n[agents]\nenabled = [" + enabled + "]\n\n" +
		"[recipes." + e.recipe + "]\nenabled = true\n")
}

func (e *hookPortEnv) writeManifest(text string) {
	e.t.Helper()
	WriteFile(e.t, e.path("ai-specs/ai-specs.toml"), text)
}

func (e *hookPortEnv) manifestText() string { return ReadFile(e.t, e.path("ai-specs/ai-specs.toml")) }

func (e *hookPortEnv) appendManifest(text string) { e.writeManifest(e.manifestText() + text) }

// withoutRecipe is the manifest cut at its first recipe table, as the Python did.
func (e *hookPortEnv) withoutRecipe() string {
	return strings.SplitN(e.manifestText(), "[recipes.", 2)[0]
}

func (e *hookPortEnv) lock() string { return ReadFile(e.t, e.path("ai-specs/.ai-specs.lock")) }

func (e *hookPortEnv) lockTOML() *toml.Table {
	e.t.Helper()
	root, err := toml.Parse([]byte(e.lock()))
	if err != nil {
		e.t.Fatalf("lock does not parse: %v", err)
	}
	return root
}

func (e *hookPortEnv) syncRaw(args ...string) Result {
	e.t.Helper()
	return RunWith(e.t, e.root, Options{Home: e.home}, append([]string{"sync"}, args...)...)
}

func (e *hookPortEnv) sync() Result {
	e.t.Helper()
	r := e.syncRaw()
	if r.Code != 0 {
		e.t.Fatalf("sync failed: exit %d\n%s%s", r.Code, r.Stdout, r.Stderr)
	}
	return r
}

func (e *hookPortEnv) seedAndSync(recipe, hook, event, matcher string, agents ...string) Result {
	e.t.Helper()
	e.seed(recipe, hook, event, matcher)
	e.manifest(agents...)
	return e.sync()
}

func (e *hookPortEnv) seedShell(agents ...string) {
	e.t.Helper()
	e.seed(hookPortRecipe, hookPortHookID, "pre-tool-use", "Bash")
	e.manifest(agents...)
}

func (e *hookPortEnv) read(rel string) string { return ReadFile(e.t, e.path(rel)) }

func (e *hookPortEnv) write(rel, content string) { WriteFile(e.t, e.path(rel), content) }

func (e *hookPortEnv) exists(rel string) bool {
	_, err := os.Lstat(e.path(rel))
	return err == nil
}

func hookPortEq(t *testing.T, label string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n got: %q\nwant: %q", label, got, want)
	}
}

func hookPortJSON(t *testing.T, text string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(text), &v); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, text)
	}
	return v
}

func hookPortNoBackups(t *testing.T, target string) {
	t.Helper()
	if matches, _ := filepath.Glob(target + ".bak*"); len(matches) != 0 {
		t.Errorf("unexpected backups of %s: %v", target, matches)
	}
}

func hookPortUnrecorded(target, servers string) string {
	return fmt.Sprintf("    ! %s: MCP servers not recorded as ai-specs-managed: %s (remove them if ai-specs generated them)\n", target, servers)
}

func hookPortPreservedJSON(target, name string) string {
	return fmt.Sprintf("    ! preserved user MCP server %q in %s (not recorded as ai-specs-managed; delete that entry and run sync to regenerate it)\n", name, target)
}

func hookPortPreservedCodex(target, name string) string {
	return fmt.Sprintf("    ! preserved user MCP server %q in %s (not recorded as ai-specs-managed)\n", name, target)
}

func hookPortInvalidJSON(target, backup string) string {
	return fmt.Sprintf("warning: invalid JSON in %s; backed up to %s\n", target, backup)
}

// hookPortSection returns the keys of one lock table (nil when absent).
func hookPortSection(t *testing.T, root *toml.Table, names ...string) []string {
	t.Helper()
	tbl := root
	for _, name := range names {
		next, ok := tbl.Table(name)
		if !ok {
			return nil
		}
		tbl = next
	}
	return tbl.Keys()
}

func hookPortHas(keys []string, key string) bool {
	for _, k := range keys {
		if k == key {
			return true
		}
	}
	return false
}

// hookPortMCPRecord is the MCP ownership record of a lock: (mcp, mcp-block).
func hookPortMCPRecord(t *testing.T, text string) [2]map[string]any {
	t.Helper()
	root, err := toml.Parse([]byte(text))
	if err != nil {
		t.Fatalf("lock does not parse: %v", err)
	}
	var out [2]map[string]any
	for i, name := range []string{"mcp", "mcp-block"} {
		out[i] = map[string]any{}
		if tbl, ok := root.Table(name); ok {
			out[i] = tbl.Any()
		}
	}
	return out
}

func hookPortParse(t *testing.T, data string) *toml.Table {
	t.Helper()
	tbl, err := toml.Parse([]byte(data))
	if err != nil {
		t.Fatalf("does not parse as TOML: %v\n%s", err, data)
	}
	return tbl
}

// hookPortServers is the parsed mcp_servers table of a Codex config.
func hookPortServers(t *testing.T, data string) map[string]any {
	t.Helper()
	tbl, ok := hookPortParse(t, data).Table("mcp_servers")
	if !ok {
		t.Fatalf("no mcp_servers table:\n%s", data)
	}
	return tbl.Any()
}

func hookPortSHA(data string) string {
	sum := sha256.Sum256([]byte(data))
	return hex.EncodeToString(sum[:])
}

// ── JSON and MCP ownership ────────────────────────────────────────────────

func TestHookPortRecipeMCPNaNDoesNotRemoveUserFieldsOnResync(t *testing.T) {
	e := hookPortNew(t)
	e.seedShell("claude")
	e.write("AGENTS.md", "# S4 probe\n")
	// MCP is rendered only when the manifest declares servers.
	e.appendManifest("\n[mcp.demo]\ncommand = 'echo'\n")
	recipe := filepath.Join(e.base, "recipe-mcp.json")
	WriteFile(t, recipe, `{"delta":{"command":"echo","env":{"K":NaN}}}`+"\n")
	target := e.path(".mcp.json")
	original := `{"manual":{"setting":"keep me"}}` + "\n"
	WriteFile(t, target, original)

	for attempt := 1; attempt <= 2; attempt++ {
		r := RunWith(t, e.root, Options{Home: e.home, TmpDir: e.base, NoProjectPath: true},
			"sync-agent", "--claude", "--source-root", e.root, "--target", e.root, "--recipe-mcp", recipe)
		if r.Code != 1 {
			t.Fatalf("attempt %d: exit %d, want 1\n%s", attempt, r.Code, r.Output())
		}
		hookPortEq(t, "stderr", r.Stderr, "error: "+recipe+": invalid JSON: non-finite constant NaN/Infinity\n")
		text := ReadFile(t, target)
		if !json.Valid([]byte(text)) {
			t.Errorf("attempt %d: target is not valid JSON: %q", attempt, text)
		}
		hookPortEq(t, "target", text, original)
		hookPortNoBackups(t, target)
	}
}

func TestHookPortValidNumericExtremesSurviveTwoSyncs(t *testing.T) {
	e := hookPortNew(t)
	e.seedShell("claude")
	e.appendManifest(hookPortMCPDemo)
	targets := []string{e.path(".claude/settings.json"), e.path(".mcp.json")}
	const seed = `{"plus":1e400,"minus":-1e400,"zero":-0,"small":1e-400,"big":123456789012345678901234567890}`
	for _, target := range targets {
		WriteFile(t, target, seed)
	}
	for attempt := 1; attempt <= 2; attempt++ {
		hookPortEq(t, fmt.Sprintf("sync %d stderr", attempt), e.sync().Stderr, "")
		for _, target := range targets {
			hookPortNoBackups(t, target)
			var doc map[string]json.RawMessage
			if err := json.Unmarshal([]byte(ReadFile(t, target)), &doc); err != nil {
				t.Fatalf("%s: %v", target, err)
			}
			for _, key := range []string{"plus", "minus", "zero", "small", "big"} {
				if _, ok := doc[key]; !ok {
					t.Errorf("sync %d dropped %q from %s", attempt, key, target)
				}
			}
		}
	}
}

func TestHookPortInvalidHookAndMCPJSONBackedUpBeforeRegeneration(t *testing.T) {
	e := hookPortNew(t)
	e.seedShell("claude")
	e.appendManifest(hookPortMCPDemo)
	hook, mcp := ".claude/settings.json", ".mcp.json"
	original := "{\r\n  \"user\": true,\r\n}\r\n"
	for _, rel := range []string{hook, mcp} {
		e.write(rel, original)
	}
	r := e.sync()
	if !strings.HasSuffix(r.Stdout, hookPortComplete) {
		t.Errorf("stdout = %q", r.Stdout)
	}
	hookPortEq(t, "stderr", r.Stderr,
		hookPortInvalidJSON(e.path(hook), e.path(hook)+".bak")+hookPortInvalidJSON(e.path(mcp), e.path(mcp)+".bak"))
	for _, rel := range []string{hook, mcp} {
		hookPortEq(t, rel+".bak", e.read(rel+".bak"), original)
	}
	var settings struct {
		Hooks struct {
			PreToolUse []map[string]any
		}
	}
	if err := json.Unmarshal([]byte(e.read(hook)), &settings); err != nil {
		t.Fatal(err)
	}
	var managed []any
	for _, entry := range settings.Hooks.PreToolUse {
		managed = append(managed, entry["_ai_specs_managed"])
	}
	hookPortEq(t, "managed hooks", managed, []any{"ai-specs:hooks:" + hookPortRecipe + ":shell-gate"})
	hookPortEq(t, "mcp", hookPortJSON(t, e.read(mcp)),
		hookPortJSON(t, `{"mcpServers": {"demo": {"command": "echo", "args": [], "env": {}}}}`))

	e.writeManifest(e.withoutRecipe())
	edited := "{ // keep this comment\n}\n"
	e.write(hook, edited)
	r = e.sync()
	if !strings.HasSuffix(r.Stdout, hookPortComplete) {
		t.Errorf("second stdout = %q", r.Stdout)
	}
	hookPortEq(t, "second stderr", r.Stderr, hookPortInvalidJSON(e.path(hook), e.path(hook)+".bak.1"))
	hookPortEq(t, "regenerated settings", hookPortJSON(t, e.read(hook)), map[string]any{})
	hookPortEq(t, hook+".bak", e.read(hook+".bak"), original)
	hookPortEq(t, hook+".bak.1", e.read(hook+".bak.1"), edited)
}

func TestHookPortMCPMergeKeepsUserServersAndPrunesManagedOnes(t *testing.T) {
	e := hookPortNew(t)
	e.seedShell("claude")
	e.appendManifest(hookPortMCPDemo)
	target := e.path(".mcp.json")
	WriteFile(t, target, `{"mcpServers": {"mine": {"command": "user-cmd"}}}`+"\n")

	// The first sync finds a server it never recorded: one upgrade notice.
	hookPortEq(t, "first stderr", e.sync().Stderr, hookPortUnrecorded(target, "mine"))
	want := hookPortJSON(t, `{"mine": {"command": "user-cmd"}, "demo": {"command": "echo", "args": [], "env": {}}}`)
	hookPortEq(t, "servers", hookPortJSON(t, ReadFile(t, target)).(map[string]any)["mcpServers"], want)
	first := ReadFile(t, target)
	hookPortEq(t, "second stderr", e.sync().Stderr, "")
	hookPortEq(t, "second target", ReadFile(t, target), first)

	// Removing the manifest server deletes only the managed entry, even though
	// no [mcp.*] server remains.
	e.writeManifest(strings.Replace(e.manifestText(), hookPortMCPDemo, "", 1))
	hookPortEq(t, "third stderr", e.sync().Stderr, "")
	hookPortEq(t, "pruned servers", hookPortJSON(t, ReadFile(t, target)).(map[string]any)["mcpServers"],
		hookPortJSON(t, `{"mine": {"command": "user-cmd"}}`))
	if strings.Contains(e.lock(), `"demo"`) {
		t.Errorf("lock still records demo:\n%s", e.lock())
	}
}

func TestHookPortMCPLegacyGeneratedEntriesAreAdoptedThenUpdated(t *testing.T) {
	e := hookPortNew(t)
	e.seedShell("claude", "cursor", "pi")
	e.appendManifest("\n[mcp.demo]\ncommand = 'cmd-a'\n")
	rels := []string{".mcp.json", ".cursor/mcp.json", ".pi/mcp.json"}
	for _, rel := range rels {
		e.write(rel, `{"mcpServers":{"demo":{"command":"cmd-a","args":[],"env":{}}}}`+"\n")
	}

	// Adopted, not preserved: no collision line, nothing else on stderr.
	hookPortEq(t, "adoption stderr", e.sync().Stderr, "")
	demo := func(command string) any {
		return map[string]any{"command": command, "args": []any{}, "env": map[string]any{}}
	}
	for _, rel := range rels {
		hookPortEq(t, rel, hookPortJSON(t, e.read(rel)).(map[string]any)["mcpServers"].(map[string]any)["demo"], demo("cmd-a"))
	}
	lock := e.lock()
	for _, rel := range rels {
		if !strings.Contains(lock, `[mcp."`+rel+`"]`) {
			t.Errorf("lock has no ownership record for %s:\n%s", rel, lock)
		}
	}

	e.writeManifest(strings.Replace(e.manifestText(), "command = 'cmd-a'", "command = 'cmd-b'", 1))
	hookPortEq(t, "update stderr", e.sync().Stderr, "")
	for _, rel := range rels {
		hookPortEq(t, rel, hookPortJSON(t, e.read(rel)).(map[string]any)["mcpServers"].(map[string]any)["demo"], demo("cmd-b"))
	}
}

func TestHookPortMCPLegacyEntryThatDiffersIsPreservedByteIdentical(t *testing.T) {
	e := hookPortNew(t)
	e.seedShell("claude")
	e.appendManifest("\n[mcp.demo]\ncommand = 'cmd-b'\n")
	target := e.path(".mcp.json")
	original := `{"mcpServers":{"demo":{"command":"cmd-a","args":[],"env":{}}}}` + "\n"
	WriteFile(t, target, original)

	notice := hookPortPreservedJSON(target, "demo")
	hookPortEq(t, "first stderr", e.sync().Stderr, notice)
	hookPortEq(t, "first target", ReadFile(t, target), original)
	// Stable: the same line every sync, and the user bytes never change.
	hookPortEq(t, "second stderr", e.sync().Stderr, notice)
	hookPortEq(t, "second target", ReadFile(t, target), original)
}

func TestHookPortAdoptionPreservesNeighboringUserEntryBytes(t *testing.T) {
	e := hookPortNew(t)
	e.seedShell("claude")
	e.appendManifest("\n[mcp.same]\ncommand='cmd-a'\n[mcp.foo]\ncommand='cmd-a'\n")
	target := e.path(".mcp.json")
	const user = `{ "command" : "user-cmd" }`
	WriteFile(t, target, `{"mcpServers":{"same":{"command":"cmd-a","args":[],"env":{}},"foo":`+user+"}}\n")
	e.sync()
	if !strings.Contains(ReadFile(t, target), user) {
		t.Errorf("neighbour bytes were rewritten:\n%s", ReadFile(t, target))
	}
	hookPortEq(t, "recorded servers", hookPortSection(t, e.lockTOML(), "mcp", ".mcp.json"), []string{"same"})
}

func TestHookPortAdoptionDoesNotRoundDistinctNumbersIntoAMatch(t *testing.T) {
	e := hookPortNew(t)
	e.seedShell("claude")
	e.appendManifest("\n[mcp.foo]\ncommand='cmd-a'\nextra=0.1\n")
	target := e.path(".mcp.json")
	original := `{"mcpServers":{"foo":{"command":"cmd-a","args":[],"env":{},"extra":0.10000000000000001}}}` + "\n"
	WriteFile(t, target, original)
	if stderr := e.sync().Stderr; !strings.Contains(stderr, `preserved user MCP server "foo"`) {
		t.Errorf("no collision notice: %q", stderr)
	}
	hookPortEq(t, "target", ReadFile(t, target), original)
}

func TestHookPortManagedMCPResyncStillNormalizesAndReports(t *testing.T) {
	e := hookPortNew(t)
	e.seedShell("claude")
	e.appendManifest("\n[mcp.foo]\ncommand='cmd-a'\n")
	e.sync()
	target := e.path(".mcp.json")
	canonical := ReadFile(t, target)
	WriteFile(t, target, `{"mcpServers":{"foo":{"env":{},"command":"cmd-a","args":[]}}}`+"\n")
	r := e.syncRaw("--verbose")
	if r.Code != 0 || r.Stderr != "" {
		t.Fatalf("exit %d, stderr %q", r.Code, r.Stderr)
	}
	hookPortEq(t, "target", ReadFile(t, target), canonical)
	if want := "  ✓ claude → " + target + " (1 server(s))\n"; !strings.Contains(r.Stdout, want) {
		t.Errorf("stdout lacks %q:\n%s", want, r.Stdout)
	}
}

func TestHookPortCorruptMCPTargetIsBackedUpWhenPruningLastServer(t *testing.T) {
	e := hookPortNew(t)
	e.seedShell("claude")
	base := e.manifestText()
	e.writeManifest(base + "\n[mcp.demo]\ncommand = 'echo'\n")
	e.sync()

	target := e.path(".mcp.json")
	corrupt := `{"mcpServers":{"demo":{"command":"echo"}},}` + "\r\n"
	WriteFile(t, target, corrupt)
	e.writeManifest(base)
	r := e.sync()

	if want := hookPortInvalidJSON(target, target+".bak"); !strings.Contains(r.Stderr, want) {
		t.Errorf("stderr lacks %q: %q", want, r.Stderr)
	}
	hookPortEq(t, ".mcp.json.bak", ReadFile(t, target+".bak"), corrupt)
	servers, _ := hookPortJSON(t, ReadFile(t, target)).(map[string]any)["mcpServers"].(map[string]any)
	if _, ok := servers["demo"]; ok {
		t.Errorf("pruned server survived: %v", servers)
	}
	if strings.Contains(e.lock(), "[mcp.") {
		t.Errorf("lock still records an MCP target:\n%s", e.lock())
	}
}

func TestHookPortWarnsAboutUnrecordedMCPOnUpgradeAfterManifestRemoval(t *testing.T) {
	e := hookPortNew(t)
	e.seedShell("claude")
	target := e.path(".mcp.json")
	// Old generated output has no per-target ownership record.
	original := `{"mcpServers":{"legacy":{"command":"echo","args":[],"env":{}}}}` + "\n"
	WriteFile(t, target, original)

	r := e.sync()
	if !regexp.MustCompile(`(?im)^.*(?:unrecorded|not recorded|ownership).*$`).MatchString(r.Stderr) {
		t.Errorf("no ownership notice: %q", r.Stderr)
	}
	hookPortEq(t, "target", ReadFile(t, target), original)

	// The notice is recorded once and never repeated.
	hookPortEq(t, "second stderr", e.sync().Stderr, "")
	hookPortEq(t, "second target", ReadFile(t, target), original)

	base := e.manifestText()
	e.writeManifest(base + "\n[mcp.legacy]\ncommand = 'replacement'\n")
	if stderr := e.sync().Stderr; !strings.Contains(stderr, `preserved user MCP server "legacy"`) {
		t.Errorf("no collision notice: %q", stderr)
	}
	hookPortEq(t, "colliding target", ReadFile(t, target), original)

	e.writeManifest(base)
	hookPortEq(t, "final stderr", e.sync().Stderr, "")
	hookPortEq(t, "final target", ReadFile(t, target), original)
	if !strings.Contains(e.lock(), "[mcp.\".mcp.json\"]\n") {
		t.Errorf("lock has no record for .mcp.json:\n%s", e.lock())
	}
}

// ── Codex MCP ownership ───────────────────────────────────────────────────

func hookPortCodexEnv(t *testing.T) (e *hookPortEnv, base, target string) {
	t.Helper()
	e = hookPortNew(t)
	e.seedShell("codex")
	return e, e.manifestText(), e.path(".codex/config.toml")
}

func TestHookPortCodexMCPCollisionSurvivesWritesAndPrune(t *testing.T) {
	e, base, target := hookPortCodexEnv(t)
	mustMkdir(t, filepath.Dir(target))
	for _, header := range []string{"same", "'same'", `"same"`, `"\u0073ame"`} {
		t.Run(header, func(t *testing.T) {
			WriteFile(t, target, "[mcp_servers."+header+"]\ncommand = \"user-command\"\n")
			user := ReadFile(t, target)
			e.writeManifest(base + "\n[mcp.same]\ncommand = \"manifest-command\"\n[mcp.new]\ncommand = \"new-command\"\n")
			r := e.sync()
			hookPortEq(t, "stderr", r.Stderr, hookPortPreservedCodex(target, "same"))
			servers := hookPortServers(t, ReadFile(t, target))
			hookPortEq(t, "same", servers["same"], map[string]any{"command": "user-command"})
			hookPortEq(t, "new", servers["new"].(map[string]any)["command"], "new-command")
			// Everything outside the managed block is byte-identical.
			if !strings.HasPrefix(ReadFile(t, target), user) {
				t.Errorf("user bytes changed:\n%s", ReadFile(t, target))
			}
			e.writeManifest(base)
			e.sync()
			hookPortEq(t, "after prune", hookPortServers(t, ReadFile(t, target)),
				map[string]any{"same": map[string]any{"command": "user-command"}})
		})
	}
}

func TestHookPortCodexPruneKeepsEscapedTableTextInsideMultilineString(t *testing.T) {
	e, base, target := hookPortCodexEnv(t)
	e.writeManifest(base + "\n[mcp.same]\ncommand = \"echo\"\n")
	e.sync()

	user := "user_note = \"\"\"\n[mcp_servers.\"\\u0073ame\"]\nthis is user text, not a table\n\"\"\"\n"
	WriteFile(t, target, user+"\n"+ReadFile(t, target))
	e.writeManifest(base)
	hookPortEq(t, "stderr", e.sync().Stderr, "")

	hookPortEq(t, "target", ReadFile(t, target), user)
	hookPortEq(t, "parsed", hookPortParse(t, ReadFile(t, target)).Any(), hookPortParse(t, user).Any())
}

func TestHookPortCodexMCPInlineServerIsNotDuplicated(t *testing.T) {
	e, base, target := hookPortCodexEnv(t)
	e.writeManifest(base + "\n[mcp.same]\ncommand = \"manifest\"\n[mcp.other]\ncommand = \"managed\"\n")
	original := "[mcp_servers]\nsame = { command = \"user\" }\n"
	WriteFile(t, target, original)

	r := e.sync()
	hookPortEq(t, "stderr", r.Stderr, hookPortPreservedCodex(target, "same"))
	servers := hookPortServers(t, ReadFile(t, target))
	hookPortEq(t, "same", servers["same"], map[string]any{"command": "user"})
	hookPortEq(t, "other", servers["other"].(map[string]any)["command"], "managed")

	e.writeManifest(base)
	e.sync()
	hookPortEq(t, "target", ReadFile(t, target), original)
}

func TestHookPortCodexArrayRowDoesNotHideRootMCPAssignment(t *testing.T) {
	e, base, target := hookPortCodexEnv(t)
	e.writeManifest(base + "\n[mcp.same]\ncommand = \"managed\"\n")
	e.sync()

	original := "user_choices = [\n  [\"same\"]\n]\nmcp_servers.same.command = \"user\"\n"
	expected := hookPortParse(t, original).Any()
	WriteFile(t, target, original)
	e.writeManifest(base + "\n[mcp.same]\ncommand = \"replacement\"\n")

	if r := e.syncRaw(); r.Code != 0 && r.Code != 1 {
		t.Fatalf("exit %d: %s", r.Code, r.Stderr)
	}
	hookPortEq(t, "target", ReadFile(t, target), original)
	hookPortEq(t, "parsed", hookPortParse(t, ReadFile(t, target)).Any(), expected)
}

func TestHookPortCodexPruneKeepsCommentForNextUserTable(t *testing.T) {
	e, base, target := hookPortCodexEnv(t)
	e.writeManifest(base + "\n[mcp.same]\ncommand = \"echo\"\n")
	e.sync()

	user := "# User note for the features below.\n[features]\nshell_tool = true\n"
	WriteFile(t, target, ReadFile(t, target)+"\n"+user)
	e.writeManifest(base)
	e.sync()

	hookPortEq(t, "target", ReadFile(t, target), user)
}

func TestHookPortCodexMarkerExampleInsideUserStringIsNeverRemoved(t *testing.T) {
	e, _, target := hookPortCodexEnv(t)
	original := "developer_instructions = \"\"\"\nExample:\n" + hookPortCodexBegin +
		"[mcp_servers.same]\ncommand=\"example\"\n" + hookPortCodexEnd + "End example.\n\"\"\"\n"
	WriteFile(t, target, original)

	if r := e.syncRaw(); r.Code != 0 && r.Code != 1 {
		t.Fatalf("exit %d: %s", r.Code, r.Stderr)
	}
	hookPortEq(t, "target", ReadFile(t, target), original)
}

func TestHookPortCodexMovedBeginMarkerCannotDeleteUserTable(t *testing.T) {
	e, base, target := hookPortCodexEnv(t)
	e.writeManifest(base + "\n[mcp.same]\ncommand = \"managed\"\n")
	user := "[features]\nshell_tool = true\n"
	WriteFile(t, target, user)
	e.sync()

	_, rest, _ := strings.Cut(ReadFile(t, target), hookPortCodexBegin)
	moved := hookPortCodexBegin + user + rest
	WriteFile(t, target, moved)
	e.writeManifest(base)

	r := e.syncRaw()
	if r.Code == 1 {
		hookPortEq(t, "target", ReadFile(t, target), moved)
		return
	}
	if r.Code != 0 {
		t.Fatalf("exit %d: %s", r.Code, r.Stderr)
	}
	hookPortEq(t, "parsed", hookPortParse(t, ReadFile(t, target)).Any(), hookPortParse(t, user).Any())
}

func TestHookPortCodexDottedManifestNameCannotModifyUserServer(t *testing.T) {
	e, _, target := hookPortCodexEnv(t)
	e.appendManifest("\n[mcp.\"dev.server\"]\ncommand = \"owned\"\n")
	original := "[mcp_servers.dev]\ncommand = \"user\"\n"
	WriteFile(t, target, original)

	r := e.syncRaw()
	if r.Code == 1 {
		hookPortEq(t, "target", ReadFile(t, target), original)
		return
	}
	if r.Code != 0 {
		t.Fatalf("exit %d: %s", r.Code, r.Stderr)
	}
	servers := hookPortServers(t, ReadFile(t, target))
	hookPortEq(t, "dev", servers["dev"], map[string]any{"command": "user"})
	hookPortEq(t, "dev.server", servers["dev.server"].(map[string]any)["command"], "owned")
}

func TestHookPortCodexMovedEndCannotDeleteUnownedMCPServer(t *testing.T) {
	e, base, target := hookPortCodexEnv(t)
	e.writeManifest(base + "\n[mcp.same]\ncommand = \"managed\"\n")
	e.sync()

	user := "[mcp_servers.user_owned]\ncommand = \"keep-user\"\n"
	WriteFile(t, target, ReadFile(t, target)+"\n"+user)
	moved := strings.Replace(ReadFile(t, target), hookPortCodexEnd, "", 1) + "\n" + hookPortCodexEnd
	WriteFile(t, target, moved)
	e.writeManifest(base)

	r := e.syncRaw()
	if r.Code == 1 {
		hookPortEq(t, "target", ReadFile(t, target), moved)
		return
	}
	if r.Code != 0 {
		t.Fatalf("exit %d: %s", r.Code, r.Stderr)
	}
	hookPortEq(t, "servers", hookPortServers(t, ReadFile(t, target)),
		map[string]any{"user_owned": map[string]any{"command": "keep-user"}})
}

func TestHookPortCodexMovedEndCannotDeleteUserComment(t *testing.T) {
	e, base, target := hookPortCodexEnv(t)
	e.writeManifest(base + "\n[mcp.same]\ncommand = \"managed\"\n")
	e.sync()

	const note = "# User note for features: keep enabled on this machine.\n"
	before := ReadFile(t, target) + "\n" + note + "[features]\nshell_tool = true\n"
	WriteFile(t, target, before)
	moved := strings.Replace(strings.Replace(before, hookPortCodexEnd, "", 1), note, note+hookPortCodexEnd, 1)
	WriteFile(t, target, moved)
	e.writeManifest(base)

	r := e.syncRaw()
	if r.Code == 1 {
		hookPortEq(t, "target", ReadFile(t, target), moved)
		return
	}
	if r.Code != 0 {
		t.Fatalf("exit %d: %s", r.Code, r.Stderr)
	}
	if !strings.Contains(ReadFile(t, target), note) {
		t.Errorf("user comment deleted:\n%s", ReadFile(t, target))
	}
}

func TestHookPortCodexPruneDoesNotDeleteInlineUserComment(t *testing.T) {
	e, base, target := hookPortCodexEnv(t)
	e.writeManifest(base + "\n[mcp.same]\ncommand = \"managed\"\n")
	e.sync()

	const note = "# User note: keep this explanation."
	annotated := strings.Replace(ReadFile(t, target), "[mcp_servers.same]\n", "[mcp_servers.same] "+note+"\n", 1)
	if !strings.Contains(annotated, note) {
		t.Fatalf("fixture lost the note:\n%s", annotated)
	}
	WriteFile(t, target, annotated)
	originalLock := e.lock()
	e.writeManifest(base)

	r := e.syncRaw()
	if r.Code == 1 {
		hookPortEq(t, "target", ReadFile(t, target), annotated)
		// The brief baseline is restamped for the changed manifest, so compare the
		// MCP ownership record, which this refusal must leave untouched.
		hookPortEq(t, "mcp record", hookPortMCPRecord(t, e.lock()), hookPortMCPRecord(t, originalLock))
		return
	}
	if r.Code != 0 {
		t.Fatalf("exit %d: %s", r.Code, r.Stderr)
	}
	if !strings.Contains(ReadFile(t, target), note) {
		t.Errorf("inline comment deleted:\n%s", ReadFile(t, target))
	}
}

func TestHookPortCodexHashlessManagedBlockDoesNotLoseInlineComment(t *testing.T) {
	e, base, target := hookPortCodexEnv(t)
	e.writeManifest(base + "\n[mcp.same]\ncommand = \"managed\"\n")
	e.sync()

	const note = "# An inline note from the user: retain this."
	annotated := strings.Replace(ReadFile(t, target), "[mcp_servers.same]\n", "[mcp_servers.same] "+note+"\n", 1)
	if !strings.Contains(annotated, note) {
		t.Fatalf("fixture lost the note:\n%s", annotated)
	}
	block := regexp.MustCompile(`(?m)^\[mcp-block\."\.codex/config\.toml"\]\nsha256 = "[0-9a-f]{64}"\n\n?`)
	if n := len(block.FindAllString(e.lock(), -1)); n != 1 {
		t.Fatalf("lock carries %d block records, want 1:\n%s", n, e.lock())
	}
	hashless := block.ReplaceAllString(e.lock(), "")
	e.write("ai-specs/.ai-specs.lock", hashless)
	WriteFile(t, target, annotated)
	e.writeManifest(base)

	r := e.syncRaw()
	if r.Code == 1 {
		hookPortEq(t, "target", ReadFile(t, target), annotated)
		// The brief baseline is restamped for the changed manifest, so compare the
		// MCP ownership record this refusal must leave alone.
		hookPortEq(t, "mcp record", hookPortMCPRecord(t, e.lock()), hookPortMCPRecord(t, hashless))
	} else {
		if r.Code != 0 {
			t.Fatalf("exit %d: %s", r.Code, r.Stderr)
		}
		if !strings.Contains(ReadFile(t, target), note) {
			t.Errorf("inline comment deleted:\n%s", ReadFile(t, target))
		}
	}

	// The refusal above proved the annotation survived. Now the user explicitly
	// removes the block and asks sync to rebuild it.
	WriteFile(t, target, "")
	e.writeManifest(base + "\n[mcp.same]\ncommand = \"recovered\"\n")
	e.sync()

	rendered := ReadFile(t, target)
	hookPortEq(t, "recovered command", hookPortServers(t, rendered)["same"].(map[string]any)["command"], "recovered")
	blocks, ok := e.lockTOML().Table("mcp-block")
	if !ok {
		t.Fatalf("lock lost its block record:\n%s", e.lock())
	}
	entry, _ := blocks.Table(".codex/config.toml")
	sha, _ := entry.String("sha256")
	hookPortEq(t, "block sha256", sha, hookPortSHA(rendered))
}

// ── Hook shim ownership ───────────────────────────────────────────────────

var hookPortShimDirs = [][2]string{{".cursor/hooks", "sh"}, {".opencode/plugin", "ts"}, {".pi/extensions", "ts"}, {".omp/extensions", "ts"}}

func (e *hookPortEnv) shims() []string {
	var out []string
	for _, d := range hookPortShimDirs {
		out = append(out, d[0]+"/"+e.shimBase()+"."+d[1])
	}
	return out
}

func TestHookPortRemovedRecipePrunesAllWiring(t *testing.T) {
	e := hookPortNew(t)
	e.seedAndSync(hookPortRecipe, hookPortHookID, "pre-tool-use", "Bash", "claude", "cursor", "opencode", "pi", "omp")
	paths := append([]string{e.scriptPath()}, e.shims()...)
	for _, rel := range paths {
		if info, err := os.Stat(e.path(rel)); err != nil || !info.Mode().IsRegular() {
			t.Fatalf("%s was not written: %v", rel, err)
		}
	}
	e.writeManifest(e.withoutRecipe())
	e.sync()
	paths = append(paths, "ai-specs/recipes/"+hookPortRecipe)
	var left []string
	for _, rel := range paths {
		if e.exists(rel) {
			left = append(left, rel)
		}
	}
	if len(left) != 0 {
		t.Errorf("wiring survived the recipe removal: %v", left)
	}
	for _, config := range []string{".claude/settings.json", ".cursor/hooks.json"} {
		if strings.Contains(e.read(config), "ai-specs:hooks:"+hookPortRecipe+":") {
			t.Errorf("%s still names the removed recipe:\n%s", config, e.read(config))
		}
	}
	if strings.Contains(e.lock(), e.scriptPath()) {
		t.Errorf("lock still records the launcher:\n%s", e.lock())
	}
}

func hookPortSubrepoSetup(t *testing.T) (e *hookPortEnv, withSubrepo, rel string) {
	t.Helper()
	e = hookPortNew(t)
	e.seedShell("pi")
	withSubrepo = strings.Replace(e.manifestText(), "[project]\n", "[project]\nsubrepos = [\"sub-a\"]\n", 1)
	e.writeManifest(withSubrepo)
	mustMkdir(t, e.path("sub-a"))
	e.sync()
	rel = "sub-a/.pi/extensions/" + hookPortRecipe + "-shell-gate.ts"
	if !hookPortHas(hookPortSection(t, e.lockTOML(), "hooks"), rel) {
		t.Fatalf("lock does not record %s:\n%s", rel, e.lock())
	}
	return e, withSubrepo, rel
}

func TestHookPortMissingSubrepoShimLosesOwnershipBeforePathReuse(t *testing.T) {
	e, _, rel := hookPortSubrepoSetup(t)
	if err := os.Remove(e.path(rel)); err != nil {
		t.Fatal(err)
	}
	e.writeManifest(e.withoutRecipe())
	e.sync()
	if hookPortHas(hookPortSection(t, e.lockTOML(), "hooks"), rel) {
		t.Errorf("lock still records the missing shim:\n%s", e.lock())
	}

	const user = "// user-authored replacement, not a generated shim\n"
	e.write(rel, user)
	e.sync()
	hookPortEq(t, "user file", e.read(rel), user)
}

func TestHookPortOmittedSubrepoShimRecordCannotRedeemAHandwrittenFile(t *testing.T) {
	e, withSubrepo, rel := hookPortSubrepoSetup(t)
	// The subrepo leaves the manifest, so no sync visits it any more: its
	// ownership record must still lose whatever authority the shim no longer backs.
	e.writeManifest(strings.Replace(strings.SplitN(withSubrepo, "[recipes.", 2)[0], "subrepos = [\"sub-a\"]\n", "", 1))
	if err := os.Remove(e.path(rel)); err != nil {
		t.Fatal(err)
	}
	e.sync()
	if hookPortHas(hookPortSection(t, e.lockTOML(), "hooks"), rel) {
		t.Errorf("lock still records the omitted subrepo shim:\n%s", e.lock())
	}

	// Re-adding the subrepo (recipe still disabled) must not delete a
	// hand-authored file that now sits at the recorded path.
	const user = "// user-authored replacement, not a generated shim\n"
	e.write(rel, user)
	e.writeManifest(strings.SplitN(withSubrepo, "[recipes.", 2)[0])
	e.sync()
	hookPortEq(t, "user file", e.read(rel), user)
}

func TestHookPortEditedShimIsPrunedByItsOwnershipRecord(t *testing.T) {
	e := hookPortNew(t)
	e.seedAndSync(hookPortRecipe, hookPortHookID, "pre-tool-use", "Bash", "claude", "cursor", "opencode", "pi", "omp")
	hooks, ok := e.lockTOML().Table("hooks")
	if !ok {
		t.Fatalf("lock has no [hooks] table:\n%s", e.lock())
	}
	const owner = "ai-specs:hooks:" + hookPortRecipe + ":shell-gate"
	for _, shim := range e.shims() {
		if got, _ := hooks.String(shim); got != owner {
			t.Errorf("lock records %s as %q, want %q", shim, got, owner)
		}
	}
	// Edit every shim and strip its generated marker: the ownership record, not
	// the marker, is what licenses the prune.
	for _, shim := range e.shims() {
		e.write(shim, "// locally edited, marker stripped\n")
	}
	e.writeManifest(e.withoutRecipe())
	e.sync()
	for _, shim := range e.shims() {
		if e.exists(shim) {
			t.Errorf("edited shim survived: %s", shim)
		}
	}
	if strings.Contains(e.lock(), "[hooks]") {
		t.Errorf("lock still has a [hooks] table:\n%s", e.lock())
	}
}

func TestHookPortRenderIdempotent(t *testing.T) {
	e := hookPortNew(t)
	e.seedAndSync(hookPortRecipe, hookPortHookID, "pre-tool-use", "Bash", "claude")
	first := e.read(".claude/settings.json")
	e.sync()
	hookPortEq(t, "second render", e.read(".claude/settings.json"), first)
}

// ── Node process boundary ─────────────────────────────────────────────────

type hookPortRecord struct {
	Command string `json:"command"`
	Input   struct {
		Cwd string `json:"cwd"`
	} `json:"input"`
	OptionsCwd *string `json:"optionsCwd"`
}

type hookPortHarness struct {
	Records []hookPortRecord `json:"records"`
	Outcome struct {
		Threw bool   `json:"threw"`
		Error string `json:"error"`
		Block bool   `json:"block"`
	} `json:"outcome"`
}

type hookPortNode struct {
	*hookPortEnv
	node, harness    string
	unrelated, valid string
	unrelatedReal    string
}

var hookPortRuntimeDirs = map[string]string{"opencode": ".opencode/plugin", "pi": ".pi/extensions", "omp": ".omp/extensions"}

// hookPortNodeEnv skips without a node binary, exactly as the Python did.
func hookPortNodeEnv(t *testing.T) *hookPortNode {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node unavailable: cannot run the process-boundary harness")
	}
	harness := filepath.Join(repoRoot, "tests", "fixtures", "workspace-context", "opencode_process_boundary.mjs")
	if _, err := os.Stat(harness); err != nil {
		t.Fatalf("missing harness fixture: %v", err)
	}
	n := &hookPortNode{hookPortEnv: hookPortNew(t), node: node, harness: harness}
	n.unrelated = filepath.Join(n.base, "unrelated-cwd")
	mustMkdir(t, n.unrelated)
	// Node's chdir resolves symlinks (macOS /var -> /private/var).
	n.unrelatedReal = n.unrelated
	if real, err := filepath.EvalSymlinks(n.unrelated); err == nil {
		n.unrelatedReal = real
	}
	n.valid = filepath.Join(n.base, "valid-dir")
	mustMkdir(t, n.valid)
	return n
}

// render syncs the real hook for one agent and returns the generated adapter.
func (n *hookPortNode) render(agent string) string {
	n.t.Helper()
	n.seedAndSync(hookPortRecipe, hookPortHookID, "pre-tool-use", "Bash", agent)
	return n.path(hookPortRuntimeDirs[agent] + "/" + n.shimBase() + ".ts")
}

// relocate builds the temporary installation (launcher plus adapter) and
// returns the relocated adapter and the launcher path.
func (n *hookPortNode) relocate(agent, generated string) (plugin, launcher string) {
	n.t.Helper()
	install := filepath.Join(n.base, "install")
	launcher = filepath.Join(install, filepath.FromSlash(n.scriptPath()))
	WriteFile(n.t, launcher, hookPortScriptBody)
	if err := os.Chmod(launcher, 0o755); err != nil {
		n.t.Fatal(err)
	}
	plugin = filepath.Join(install, filepath.FromSlash(hookPortRuntimeDirs[agent]), filepath.Base(generated))
	WriteFile(n.t, plugin, ReadFile(n.t, generated))
	return plugin, launcher
}

func (n *hookPortNode) run(kind, plugin string, extra ...string) hookPortHarness {
	n.t.Helper()
	args := append([]string{n.harness, "--kind", kind, "--plugin", plugin, "--cwd", n.unrelated}, extra...)
	cmd := exec.Command(n.node, args...)
	cmd.Stdin = strings.NewReader("")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		n.t.Fatalf("harness failed: %v\nstderr: %s\nstdout: %s", err, stderr.String(), stdout.String())
	}
	var res hookPortHarness
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		n.t.Fatalf("harness output is not JSON: %v\n%s", err, stdout.String())
	}
	return res
}

func (n *hookPortNode) single(res hookPortHarness) hookPortRecord {
	n.t.Helper()
	if len(res.Records) != 1 {
		n.t.Fatalf("want exactly one spawn record, got %+v", res)
	}
	return res.Records[0]
}

func hookPortResolve(t *testing.T, path string) string {
	t.Helper()
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatalf("resolving %s: %v", path, err)
	}
	return real
}

func hookPortOptionsCwd(rec hookPortRecord) string {
	if rec.OptionsCwd == nil {
		return "<nil>"
	}
	return *rec.OptionsCwd
}

const hookPortArgsJSON = `{"file_path":"x.py"}`

func TestHookPortOpencodeValidDirectoryTrimmedForEventAndChildCwd(t *testing.T) {
	n := hookPortNodeEnv(t)
	plugin, launcher := n.relocate("opencode", n.render("opencode"))
	// The directory carries outer whitespace; the normalized value must drive
	// both the event cwd and the spawnSync child cwd.
	res := n.run("opencode", plugin, "--directory", "  "+n.valid+"  ", "--args-json", hookPortArgsJSON)
	rec := n.single(res)
	hookPortEq(t, "launcher path (module-derived, absolute)", rec.Command, hookPortResolve(t, launcher))
	hookPortEq(t, "event cwd (outer-trimmed directory)", rec.Input.Cwd, n.valid)
	hookPortEq(t, "child spawnSync cwd", hookPortOptionsCwd(rec), n.valid)
	if res.Outcome.Threw {
		t.Errorf("outcome threw: %+v", res.Outcome)
	}
}

func TestHookPortOpencodeUnrelatedProcessCwdStillFindsLauncher(t *testing.T) {
	// The harness runs from unrelated-cwd; the valid directory is the event
	// target. The launcher must come from module location, not $PWD.
	n := hookPortNodeEnv(t)
	plugin, launcher := n.relocate("opencode", n.render("opencode"))
	rec := n.single(n.run("opencode", plugin, "--directory", n.valid, "--args-json", hookPortArgsJSON))
	hookPortEq(t, "launcher path", rec.Command, hookPortResolve(t, launcher))
	hookPortEq(t, "child spawnSync cwd", hookPortOptionsCwd(rec), n.valid)
}

func TestHookPortOpencodeInvalidDirectoryFallsBackToProcessCwd(t *testing.T) {
	for _, tc := range []struct {
		name  string
		extra func(n *hookPortNode) []string
	}{
		{"absent", func(*hookPortNode) []string { return nil }},
		{"non-string", func(*hookPortNode) []string { return []string{"--directory-json", "123"} }},
		{"whitespace only", func(*hookPortNode) []string { return []string{"--directory", "   "} }},
		{"relative", func(*hookPortNode) []string { return []string{"--directory", "relative/path"} }},
		{"nonexistent", func(n *hookPortNode) []string {
			return []string{"--directory", filepath.Join(n.base, "does-not-exist")}
		}},
		{"non-directory", func(n *hookPortNode) []string {
			plain := filepath.Join(n.base, "plain-file.txt")
			WriteFile(n.t, plain, "x")
			return []string{"--directory", plain}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n := hookPortNodeEnv(t)
			plugin, _ := n.relocate("opencode", n.render("opencode"))
			rec := n.single(n.run("opencode", plugin, append(tc.extra(n), "--args-json", hookPortArgsJSON)...))
			hookPortEq(t, "event cwd", rec.Input.Cwd, n.unrelatedReal)
			hookPortEq(t, "child spawnSync cwd", hookPortOptionsCwd(rec), n.unrelatedReal)
		})
	}
}

func TestHookPortOpencodeStatusTwoIsTheOnlyBlock(t *testing.T) {
	n := hookPortNodeEnv(t)
	plugin, _ := n.relocate("opencode", n.render("opencode"))
	res := n.run("opencode", plugin, "--directory", n.valid, "--status", "2", "--stderr", "blocked by fixture",
		"--args-json", hookPortArgsJSON)
	if !res.Outcome.Threw || !strings.Contains(res.Outcome.Error, "blocked by fixture") {
		t.Errorf("status 2 must block with the child stderr: %+v", res.Outcome)
	}
}

func TestHookPortOpencodeChildErrorFailsOpen(t *testing.T) {
	n := hookPortNodeEnv(t)
	plugin, _ := n.relocate("opencode", n.render("opencode"))
	res := n.run("opencode", plugin, "--directory", n.valid, "--error", "spawn failed", "--args-json", hookPortArgsJSON)
	if res.Outcome.Threw {
		t.Errorf("a child spawn error must fail open, not throw: %+v", res.Outcome)
	}
}

func TestHookPortOpencodeChildThrowFailsOpen(t *testing.T) {
	n := hookPortNodeEnv(t)
	plugin, _ := n.relocate("opencode", n.render("opencode"))
	res := n.run("opencode", plugin, "--directory", n.valid, "--throw", "child threw", "--args-json", hookPortArgsJSON)
	if res.Outcome.Threw {
		t.Errorf("a thrown child-process exception must fail open: %+v", res.Outcome)
	}
}

func TestHookPortPiAndOmpRelocatedExtensionFindsLauncherFromModuleLocation(t *testing.T) {
	for _, agent := range []string{"pi", "omp"} {
		t.Run(agent, func(t *testing.T) {
			n := hookPortNodeEnv(t)
			plugin, launcher := n.relocate(agent, n.render(agent))
			res := n.run(agent, plugin, "--tool", "bash", "--input-json", `{"path":"x.py"}`)
			rec := n.single(res)
			hookPortEq(t, "launcher path (module-derived, absolute)", rec.Command, hookPortResolve(t, launcher))
			hookPortEq(t, "event cwd stays process.cwd()", rec.Input.Cwd, n.unrelatedReal)
			if rec.OptionsCwd != nil {
				t.Errorf("child process must keep inheriting process cwd, got options cwd %q", *rec.OptionsCwd)
			}
			if res.Outcome.Block {
				t.Errorf("an exit-0 hook must not block: %+v", res.Outcome)
			}
			// No workspace root may be claimed: the event cwd is not the installation root.
			if rec.Input.Cwd == filepath.Join(n.base, "install") {
				t.Errorf("event cwd claims the installation root: %q", rec.Input.Cwd)
			}
		})
	}
}
