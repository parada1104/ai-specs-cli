package sync

// tdd-flow retirement: sync removes what ai-specs materialized for the recipe and
// keeps what the user edited. The README stays in place; a command copy cannot (the
// agent directory is sync's), so its bytes go to the project cache first.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/lock"
)

func seedRetiredRecord(t *testing.T, project, rel, recorded, source, kind string) {
	t.Helper()
	lockPath := filepath.Join(project, "ai-specs", ".ai-specs.lock")
	lk, err := lock.LoadLock(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	recipe, policy := "tdd-flow", "auto"
	lock.SetManagedOverride(lk, rel, lock.Sha256Bytes([]byte(recorded)), &recipe, &source, &kind, &policy)
	if err := lock.WriteLock(lockPath, lk); err != nil {
		t.Fatal(err)
	}
}

func TestSyncRetiresTDDFlowREADMEUnlessEdited(t *testing.T) {
	const rel = "ai-specs/recipes/tdd-flow/README.md"
	const notice = "  ! kept user-modified " + rel + " (recipe 'tdd-flow' is retired; delete it if you no longer need it)\n"
	shipped := func(version string) string {
		body, err := os.ReadFile("testdata/tdd-flow-readme-" + version + ".md")
		if err != nil {
			t.Fatal(err)
		}
		return string(body)
	}
	for _, tc := range []struct {
		name, body, recorded string
		kept, notice         bool
	}{
		{name: "recorded 1.0.0", body: shipped("1.0.0"), recorded: shipped("1.0.0")},
		{name: "unrecorded 1.0.0", body: shipped("1.0.0")},
		{name: "unrecorded 2.0.0", body: shipped("2.0.0")},
		{name: "recorded, unknown bytes, unedited", body: "# dev build\n", recorded: "# dev build\n"},
		{name: "recorded and edited", body: "# my notes\n", recorded: shipped("1.0.0"), kept: true, notice: true},
		{name: "unrecorded and edited", body: "# my notes\n", kept: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home, _ := spineEnv(t)
			project := spineProject(t, b1CommandsManifest+"\n[recipes.tdd-flow]\nenabled = true\n")
			path := filepath.Join(project, filepath.FromSlash(rel))
			spineWrite(t, path, tc.body, 0o644)
			if tc.recorded != "" {
				seedRetiredRecord(t, project, rel, tc.recorded, "README.md", "doc")
			}
			rc, out, errW := runB1Sync(t, home, project)
			if rc != 0 {
				t.Fatalf("sync rc=%d\n%s\n%s", rc, out, errW)
			}
			got, err := os.ReadFile(path)
			if tc.kept && (err != nil || string(got) != tc.body) {
				t.Fatalf("edited README = %q (err=%v), want it untouched", got, err)
			}
			if _, statErr := os.Lstat(filepath.Dir(path)); !tc.kept && !os.IsNotExist(statErr) {
				t.Fatalf("the materialized README or its directory survived (err=%v)", statErr)
			}
			if has := strings.Contains(out+errW, notice); has != tc.notice {
				t.Fatalf("notice = %v, want %v\n%s\n%s", has, tc.notice, out, errW)
			}
			lk, err := lock.LoadLock(filepath.Join(project, "ai-specs", ".ai-specs.lock"))
			if err != nil {
				t.Fatal(err)
			}
			if _, recorded := lk.Managed[rel]; recorded {
				t.Fatal("the lock kept the README record")
			}
			// The kept file is the user's now: later syncs stay silent about it.
			rc, out, errW = runB1Sync(t, home, project)
			if rc != 0 || strings.Contains(out+errW, "tdd-flow") {
				t.Fatalf("second sync rc=%d must not name tdd-flow\n%s\n%s", rc, out, errW)
			}
			if _, err := os.Lstat(path); tc.kept != (err == nil) {
				t.Fatalf("second sync changed the outcome: %v", err)
			}
		})
	}
}

func TestSyncBacksUpAnEditedTDDCommand(t *testing.T) {
	const rel, shipped = ".claude/commands/tdd.md", "# shipped tdd\n"
	for _, tc := range []struct {
		name, body string
		backup     bool
	}{
		{name: "unedited", body: shipped},
		{name: "edited", body: "# my tdd\n", backup: true},
	} {
		for _, verb := range []string{"sync", "sync-agent"} {
			t.Run(verb+" "+tc.name, func(t *testing.T) {
				home, _ := spineEnv(t)
				project := spinePlan(t, spineProject(t, b1CommandsManifest)).Root
				if rc, out, errW := runB1Sync(t, home, project); rc != 0 {
					t.Fatalf("seed sync rc=%d\n%s\n%s", rc, out, errW)
				}
				// An older sync's layout: a real commands directory with a recorded copy.
				dir := filepath.Join(project, ".claude", "commands")
				if err := os.Remove(dir); err != nil {
					t.Fatal(err)
				}
				spineWrite(t, filepath.Join(project, filepath.FromSlash(rel)), tc.body, 0o644)
				seedRetiredRecord(t, project, rel, shipped, "commands/tdd.md", RecipeCommandKind)

				var out, errW strings.Builder
				run, args := Run, []string{"sync", project}
				if verb == "sync-agent" {
					run, args = RunAgent, []string{"sync-agent", project, "--all"}
				}
				rc := run(args, home, strings.NewReader(""), &out, &errW)
				if rc != 0 {
					t.Fatalf("%s rc=%d\n%s\n%s", verb, rc, out.String(), errW.String())
				}
				if _, err := os.Lstat(filepath.Join(dir, "tdd.md")); !os.IsNotExist(err) {
					t.Fatalf("the retired command survived (err=%v)", err)
				}
				_, after, noticed := strings.Cut(out.String()+errW.String(), "  ! removed user-modified command "+rel+" (recipe 'tdd-flow' is retired)\n    your copy is saved at ")
				if noticed != tc.backup {
					t.Fatalf("backup notice = %v, want %v\n%s\n%s", noticed, tc.backup, out.String(), errW.String())
				}
				if tc.backup {
					saved, _, _ := strings.Cut(after, "\n")
					if got, err := os.ReadFile(saved); err != nil || string(got) != tc.body {
						t.Fatalf("backup %s = %q (err=%v), want the edited bytes", saved, got, err)
					}
				}
			})
		}
	}
}
