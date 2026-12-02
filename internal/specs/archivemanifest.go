package specs

// Building the manifest an ODD archive carries in place of the promoted delta.

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"ai-specs.dev/ai-specs/internal/planbuild"
)

// PromotionUncommitted is the evidence value recorded when the canonical spec
// still carries uncommitted changes, or when git cannot answer. The manifest
// never invents a commit.
const PromotionUncommitted = "uncommitted"

// ArchiveManifestFor builds the manifest of a change folder: every delta domain
// with the requirement names it records, and the promotion evidence of that
// domain's canonical spec.
func ArchiveManifestFor(root, folder, mode, slug, date string) (planbuild.ArchiveManifest, []string) {
	sources, blockers := deltaSpecs(folder)
	if len(blockers) > 0 {
		return planbuild.ArchiveManifest{}, blockers
	}
	manifest := planbuild.ArchiveManifest{Slug: slug, Date: date}
	for _, source := range sources {
		delta, err := ParseDeltaSpec(readFileString(source.source))
		if err != nil {
			return planbuild.ArchiveManifest{}, []string{err.Error()}
		}
		domain := planbuild.ArchiveDomain{
			Domain:    source.domain,
			Promotion: promotionEvidence(root, mode, source.domain),
		}
		for _, block := range delta.Added {
			domain.Modified = append(domain.Modified, block.Name)
		}
		for _, block := range delta.Modified {
			domain.Modified = append(domain.Modified, block.Name)
		}
		for _, block := range delta.Removed {
			domain.Removed = append(domain.Removed, block.Name)
		}
		manifest.Domains = append(manifest.Domains, domain)
	}
	return manifest, nil
}

// promotionEvidence names the commit that last modified the canonical spec of a
// domain, but only when that path is clean: an uncommitted promotion has no
// commit to name, and the manifest says so instead of guessing.
func promotionEvidence(root, mode, domain string) string {
	rel := filepath.ToSlash(filepath.Join(modeSpecsTree(mode), domain, "spec.md"))
	if status, err := gitOutput(root, "status", "--porcelain", "--", rel); err != nil || strings.TrimSpace(status) != "" {
		return PromotionUncommitted
	}
	if sha, err := gitOutput(root, "log", "-1", "--format=%H", "--", rel); err == nil {
		if sha = strings.TrimSpace(sha); sha != "" {
			return sha
		}
	}
	return PromotionUncommitted
}

// modeSpecsTree is the canonical tree of a mode, relative to the root.
func modeSpecsTree(mode string) string {
	if mode == planbuild.ModeOdd {
		return "odd/specs"
	}
	return "openspec/specs"
}

// gitOutput runs one read-only git command.
func gitOutput(root string, args ...string) (string, error) {
	out, err := exec.Command("git", append([]string{"-C", root}, args...)...).Output()
	return string(out), err
}

// readFileString reads a file, returning "" when it cannot be read.
func readFileString(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(raw)
}
