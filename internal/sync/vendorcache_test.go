package sync

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/schema"
)

// pinnedSourceRepo is a local git source with two skills, and its commit.
func pinnedSourceRepo(t *testing.T) (url, commit string) {
	t.Helper()
	repo := filepath.Join(t.TempDir(), "source")
	for _, id := range []string{"one", "two"} {
		dir := filepath.Join(repo, "skills", id)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: "+id+"\ndescription: d\n---\nbody "+id+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git := func(args ...string) string {
		cmd := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	git("config", "uploadpack.allowAnySHA1InWant", "true")
	git("add", ".")
	git("commit", "-qm", "x")
	return repo, git("rev-parse", "HEAD")
}

func pinnedSkill(id, url, commit string) *schema.SkillRef {
	return &schema.SkillRef{ID: id, Source: "dep", URL: url, Path: "skills/" + id, Ref: commit}
}

func TestPinnedSourceIsDownloadedOnceAndWorksOffline(t *testing.T) {
	url, commit := pinnedSourceRepo(t)
	home, project := t.TempDir(), t.TempDir()
	var stderr bytes.Buffer
	if err := materializeDepSkill(project, home, pinnedSkill("one", url, commit), io.Discard, &stderr); err != nil {
		t.Fatalf("first skill: %v\n%s", err, stderr.String())
	}
	// The source disappears: the second skill, and another project, need no network.
	if err := os.RemoveAll(url); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{project, t.TempDir()} {
		for _, id := range []string{"one", "two"} {
			if err := materializeDepSkill(p, home, pinnedSkill(id, url, commit), io.Discard, &stderr); err != nil {
				t.Errorf("%s offline: %v", id, err)
			}
		}
	}
	entries, err := os.ReadDir(filepath.Join(home, "cache", "vendor"))
	if err != nil || len(entries) != 1 {
		t.Errorf("cache entries = %v (%v), want one shared source", entries, err)
	}
}

func TestPinnedSourceFailureNamesItAndLeavesNoCacheEntry(t *testing.T) {
	home := t.TempDir()
	missing := filepath.Join(t.TempDir(), "missing")
	commit := strings.Repeat("a", 40)
	err := materializeDepSkill(t.TempDir(), home, pinnedSkill("one", missing, commit), io.Discard, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), missing) || !strings.Contains(err.Error(), commit) {
		t.Errorf("error = %v, want the source and the commit", err)
	}
	if entries, _ := os.ReadDir(filepath.Join(home, "cache", "vendor")); len(entries) != 0 {
		t.Errorf("a failed download left %v in the cache", entries)
	}
}
