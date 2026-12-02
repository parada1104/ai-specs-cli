package planbuild

// An ODD archive is a manifest, not a copy of the promoted delta: the change
// folder moves into odd/changes/archive/<date>-<change>/, the manifest records
// what it touched, and the delta bytes stay in git history. It lives here
// because both the archive writer (cli) and the readers (gates, planbuild) need
// it, and specs already depends on this package.

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// ArchiveManifestName is the file the manifest occupies inside an archive.
const ArchiveManifestName = "archived.md"

// ArchiveDomain is one canonical domain a change promoted into.
type ArchiveDomain struct {
	Domain     string
	Promotion  string
	Modified   []string
	Removed    []string
}

// ArchiveManifest is the whole record: the change, its date, the promotion
// evidence and every domain it touched.
type ArchiveManifest struct {
	Slug      string
	Date      string
	Promotion string
	Domains   []ArchiveDomain
}

var archiveSlugRe = regexp.MustCompile(`^#\s+archived:\s*(\S+)\s*$`)

// Render writes the manifest in its canonical form.
func (m ArchiveManifest) Render() string {
	var b strings.Builder
	fmt.Fprintf(&b, "# archived: %s\n\n", m.Slug)
	fmt.Fprintf(&b, "- date: %s\n", m.Date)
	if m.Promotion != "" {
		fmt.Fprintf(&b, "- promotion: %s\n", m.Promotion)
	}
	b.WriteString("\n## domains\n")
	for _, d := range m.Domains {
		fmt.Fprintf(&b, "\n### %s\n\n", d.Domain)
		if d.Promotion != "" && d.Promotion != m.Promotion {
			fmt.Fprintf(&b, "- promotion: %s\n", d.Promotion)
		}
		if len(d.Modified) > 0 {
			fmt.Fprintf(&b, "- modified: %s\n", strings.Join(d.Modified, ", "))
		}
		if len(d.Removed) > 0 {
			fmt.Fprintf(&b, "- removed: %s\n", strings.Join(d.Removed, ", "))
		}
	}
	return b.String()
}

// WriteArchiveManifest records the manifest inside an archive folder.
func WriteArchiveManifest(folder string, m ArchiveManifest) error {
	return os.WriteFile(filepath.Join(folder, ArchiveManifestName), []byte(m.Render()), 0o644)
}

// ParseArchiveManifest reads a manifest body. ok is false when the text is not a
// manifest at all, so a legacy two-line marker is never mistaken for one.
func ParseArchiveManifest(text string) (ArchiveManifest, bool) {
	var m ArchiveManifest
	var current *ArchiveDomain
	sawDomains := false
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, "\r")
		if match := archiveSlugRe.FindStringSubmatch(line); match != nil {
			m.Slug = match[1]
			continue
		}
		if line == "## domains" {
			sawDomains = true
			continue
		}
		if rest, ok := strings.CutPrefix(line, "### "); ok {
			m.Domains = append(m.Domains, ArchiveDomain{Domain: strings.TrimSpace(rest)})
			current = &m.Domains[len(m.Domains)-1]
			continue
		}
		key, value, ok := manifestBullet(line)
		if !ok {
			continue
		}
		switch {
		case key == "date":
			m.Date = value
		case key == "promotion" && current == nil:
			m.Promotion = value
		case key == "promotion":
			current.Promotion = value
		case key == "modified" && current != nil:
			current.Modified = splitManifestList(value)
		case key == "removed" && current != nil:
			current.Removed = splitManifestList(value)
		}
	}
	// A legacy marker is the same slug line with no domains section, so the
	// section is what makes the file a manifest.
	return m, m.Slug != "" && sawDomains
}

// ReadArchiveManifest loads the manifest of an archive folder.
func ReadArchiveManifest(folder string) (ArchiveManifest, bool) {
	raw, err := os.ReadFile(filepath.Join(folder, ArchiveManifestName))
	if err != nil {
		return ArchiveManifest{}, false
	}
	return ParseArchiveManifest(string(raw))
}

// HasArchiveManifest reports whether a folder holds a manifest that names at
// least one domain, which is what makes it the delta record of the change.
func HasArchiveManifest(folder string) bool {
	m, ok := ReadArchiveManifest(folder)
	return ok && len(m.Domains) > 0
}

// Covers reports whether the manifest records the given canonical domain.
func (m ArchiveManifest) Covers(domain string) bool {
	for _, d := range m.Domains {
		if d.Domain == domain {
			return true
		}
	}
	return false
}

// manifestBullet splits "- key: value" into its key and value.
func manifestBullet(line string) (string, string, bool) {
	rest, ok := strings.CutPrefix(strings.TrimSpace(line), "- ")
	if !ok {
		return "", "", false
	}
	key, value, ok := strings.Cut(rest, ":")
	if !ok {
		return "", "", false
	}
	return strings.TrimSpace(key), strings.TrimSpace(value), true
}

// splitManifestList splits a comma-separated requirement-name list.
func splitManifestList(value string) []string {
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
