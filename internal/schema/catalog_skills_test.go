package schema

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// antigravitySkillMaxBytes is Antigravity's per-SKILL.md byte limit.
const antigravitySkillMaxBytes = 24000

// TestCatalogSkillsUnderAntigravityLimit guarantees every catalog recipe's
// SKILL.md stays strictly under Antigravity's 24,000-byte ceiling so plugins
// validate without skill-size warnings or truncation.
func TestCatalogSkillsUnderAntigravityLimit(t *testing.T) {
	catalogRoot := filepath.Join("..", "..", "catalog", "recipes")
	found := 0
	err := filepath.WalkDir(catalogRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || d.Name() != "SKILL.md" {
			return nil
		}
		found++
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(catalogRoot, path)
		if info.Size() >= antigravitySkillMaxBytes {
			t.Errorf("catalog skill %s is %d bytes (must be strictly < %d bytes for Antigravity)",
				filepath.ToSlash(rel), info.Size(), antigravitySkillMaxBytes)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk catalog/recipes: %v", err)
	}
	if found == 0 {
		t.Fatal("expected at least one SKILL.md under catalog/recipes")
	}
	pbfPath := filepath.Join(catalogRoot, "plan-build-flow", "skills", "plan-build-flow", "SKILL.md")
	info, err := os.Stat(pbfPath)
	if err != nil {
		t.Fatalf("stat plan-build-flow SKILL.md: %v", err)
	}
	if info.Size() >= 20000 {
		t.Errorf("plan-build-flow SKILL.md is %d bytes (target strictly < 20000 bytes)", info.Size())
	}
}
