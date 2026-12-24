package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/machine"
)

func TestInitSaysWhatToTypeInTheAgentsThatHaveTheSkill(t *testing.T) {
	home, target := t.TempDir(), t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	toml := filepath.Join(target, "ai-specs.toml")
	if err := os.WriteFile(toml, []byte("[agents]\nenabled = [\"claude\", \"cursor\"]\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	next := func() string {
		var out bytes.Buffer
		writeInitNextSteps(target, home, toml, &out)
		return out.String()
	}
	if got := next(); !strings.Contains(got, "run `ai-specs guide init`") {
		t.Errorf("without the skill, init must name the guide:\n%s", got)
	}
	env, err := machine.NewEnv(home)
	if err != nil {
		t.Fatal(err)
	}
	if err := machine.Apply(env, []string{"claude", "pi"}, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	got := next()
	if !strings.Contains(got, "/ai-specs init") || strings.Contains(got, "skill:ai-specs") {
		t.Errorf("want claude only, because pi is not in the project:\n%s", got)
	}
}
