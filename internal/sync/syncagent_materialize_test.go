package sync

// GO-07 S14c/S17: the standalone fan-out resolves both its resolved-config and
// its target plan natively.
//
// The discrimination is exact and needs no network or interpreter: a
// PATH-stubbed python3 records every invocation and exits 127, so any spawn
// leaves a marker in the log and fails the step. The fan-out itself is driven
// by the manifest's declared subrepos, which is the only plan shape a real
// resolver emits.

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStandaloneMaterializeRunsNatively(t *testing.T) {
	scenarios := []struct {
		name     string
		targets  []string
		subrepos []string
	}{
		{name: "single-target body"},
		{name: "standalone fan-out", targets: []string{"one", "two"}, subrepos: []string{"one", "two"}},
	}

	for _, scenario := range scenarios {
		scenario := scenario
		t.Run(scenario.name, func(t *testing.T) {
			stubDir := t.TempDir()
			logPath := filepath.Join(stubDir, "invocations.log")
			root := t.TempDir()

			if err := os.MkdirAll(filepath.Join(root, "ai-specs"), 0o755); err != nil {
				t.Fatal(err)
			}
			manifest := "[project]\nname = \"t\"\n"
			if len(scenario.subrepos) > 0 {
				quoted := make([]string, 0, len(scenario.subrepos))
				for _, rel := range scenario.subrepos {
					quoted = append(quoted, "\""+rel+"\"")
				}
				manifest += "subrepos = [" + strings.Join(quoted, ", ") + "]\n"
			}
			manifest += "\n[recipes.alpha]\nenabled = true\n"
			if err := os.WriteFile(filepath.Join(root, "ai-specs", "ai-specs.toml"),
				[]byte(manifest), 0o644); err != nil {
				t.Fatal(err)
			}
			recipeDir := filepath.Join(root, "catalog", "recipes", "alpha")
			if err := os.MkdirAll(recipeDir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(recipeDir, "recipe.toml"),
				[]byte(syncRecipeHeader("alpha", "Alpha")), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, "AGENTS.md"), []byte("# brief\n"), 0o644); err != nil {
				t.Fatal(err)
			}

			for _, name := range scenario.targets {
				target := filepath.Join(root, name)
				if err := os.MkdirAll(target, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(target, "AGENTS.md"), []byte("# child brief\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}

			// Since GO-20 U2e T5 PR4b the whole materialize path (including the
			// recipe.toml readers) is native, so the expected log is EMPTY.
			script := "#!/bin/sh\n" +
				"printf 'STUB-CALLED %s\\n' \"$*\" >> " + logPath + "\n" +
				"exit 127\n"
			if err := os.WriteFile(filepath.Join(stubDir, "python3"), []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}

			t.Setenv("PATH", stubDir+":"+os.Getenv("PATH"))
			// The native core reaches the gate binary for the conflict and stamp
			// steps; pin the fixture-built one, exactly like the materializer
			// differentials do. It is a Go binary.
			t.Setenv("WORKTREE_GATE_BIN", materializeGateBinary(t))
			t.Setenv("AI_SPECS_GATE_OFFLINE", "1")

			var out, errOut bytes.Buffer
			rc := RunAgent([]string{"sync-agent", root}, root, nil, &out, &errOut)
			if rc != 0 {
				t.Fatalf("rc = %d, want 0\nstdout:\n%s\nstderr:\n%s", rc, out.String(), errOut.String())
			}

			// GO-20 U2e T5 PR4b removed the last python3 seam on this path (the
			// recipe.toml readers now parse in process), so the stub must never be
			// invoked at all: a missing log IS the proof.
			logged, err := os.ReadFile(logPath)
			if err != nil && !os.IsNotExist(err) {
				t.Fatalf("stub log: %v", err)
			}
			log := string(logged)
			if log != "" {
				t.Fatalf("the native materialize still spawned python3:\n%s", log)
			}
			if strings.Contains(errOut.String(), "resolved-config generation failed") {
				t.Fatalf("native resolved-config failed:\n%s", errOut.String())
			}
		})
	}
}
