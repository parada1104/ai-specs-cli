package obsidian

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Vault is one resolved vault; Folder scopes it to the project.
type Vault struct {
	client *Client
	Name   string
	Dir    string // absolute path on this machine
}

// raw runs a command in this vault. vault= only works as the first parameter;
// anywhere else Obsidian ignores it and uses whichever vault is active.
func (v *Vault) raw(args ...string) (string, error) {
	return v.client.call(append([]string{"vault=" + v.Name}, args...)...)
}

// command is raw for commands whose output never starts with user text, so a
// leading "Error:" is the command failing with exit status 0.
func (v *Vault) command(args ...string) (string, error) {
	out, err := v.raw(args...)
	if err != nil {
		return "", err
	}
	if line := strings.TrimSpace(out); strings.HasPrefix(line, "Error:") {
		return "", errors.New(strings.TrimSpace(strings.TrimPrefix(line, "Error:")))
	}
	return out, nil
}

// Folder is the project's folder in the vault. Its methods take and return note
// paths relative to it.
type Folder struct {
	vault *Vault
	path  string
}

// CleanFolder validates a vault_scope value and returns it in canonical form.
func CleanFolder(scope string) (string, error) {
	trimmed := strings.TrimSpace(scope)
	if trimmed == "" {
		return "", &Problem{FolderUnset, "This project has no folder in the vault yet.",
			"Set vault_scope under [recipes.vault-canonical-store.config] in ai-specs/ai-specs.toml, e.g. vault_scope = \"work/projects/my-app\"."}
	}
	clean, ok := inside(trimmed)
	if !ok {
		return "", &Problem{FolderUnset, fmt.Sprintf("vault_scope = %q is not a folder inside the vault.", scope),
			"Use a path relative to the vault, without a leading / and without .., e.g. vault_scope = \"work/projects/my-app\"."}
	}
	return clean, nil
}

// inside cleans a relative slash path and reports whether it stays below its base.
func inside(p string) (string, bool) {
	if strings.HasPrefix(p, "/") || strings.HasPrefix(p, "~") || strings.ContainsAny(p, "\\\x00\n\r") {
		return "", false
	}
	clean := path.Clean(p)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", false
	}
	return clean, true
}

// Folder scopes the vault to a folder CleanFolder accepted.
func (v *Vault) Folder(clean string) *Folder { return &Folder{vault: v, path: clean} }

// Exists reports whether the folder is there; Create makes it on first use.
func (f *Folder) Exists() bool {
	info, err := os.Stat(f.disk(""))
	return err == nil && info.IsDir()
}

func (f *Folder) disk(rel string) string {
	return filepath.Join(f.vault.Dir, filepath.FromSlash(f.path), filepath.FromSlash(rel))
}

// note validates a note path. Obsidian reads a dot in a name as the start of an
// extension, so anything but a known one gets .md appended: "v1.2" would
// otherwise be stored as "v1.md".
func (f *Folder) note(name string) (string, error) {
	clean, ok := inside(name)
	if !ok {
		return "", fmt.Errorf("%q is not a note path inside the project's vault folder (%s)", name, f.path)
	}
	switch strings.ToLower(path.Ext(clean)) {
	case ".md", ".canvas", ".base":
	default:
		clean += ".md"
	}
	if err := f.contained(clean); err != nil {
		return "", err
	}
	return clean, nil
}

// contained refuses a note whose existing parent leads out of the project folder
// through a symlink.
func (f *Folder) contained(rel string) error {
	base, err := filepath.EvalSymlinks(f.disk(""))
	if err != nil {
		return nil // the folder does not exist yet, so nothing in it can be a link
	}
	target := f.disk(rel)
	for {
		real, err := filepath.EvalSymlinks(target)
		if err == nil {
			if real == base || strings.HasPrefix(real, base+string(filepath.Separator)) {
				return nil
			}
			return fmt.Errorf("%q leads outside the project's vault folder (%s)", rel, f.path)
		}
		target = filepath.Dir(target)
	}
}

// Search returns the matching lines as "<note>:<line>: <text>", each one once:
// Obsidian repeats a line for every match in it.
func (f *Folder) Search(query string, limit int) ([]string, error) {
	args := []string{"search:context", "query=" + query, "path=" + f.path}
	if limit > 0 {
		args = append(args, fmt.Sprintf("limit=%d", limit))
	}
	out, err := f.vault.command(args...)
	if err != nil {
		return nil, err
	}
	var lines []string
	seen := map[string]bool{}
	for _, line := range f.relative(out) {
		if !seen[line] {
			seen[line] = true
			lines = append(lines, line)
		}
	}
	return lines, nil
}

// List returns the notes below sub, or below the whole folder when sub is empty.
func (f *Folder) List(sub string) ([]string, error) {
	full := f.path
	if sub != "" {
		clean, ok := inside(sub)
		if !ok {
			return nil, fmt.Errorf("%q is not a folder inside the project's vault folder (%s)", sub, f.path)
		}
		full = path.Join(f.path, clean)
	}
	out, err := f.vault.command("files", "folder="+full)
	if err != nil {
		return nil, err
	}
	return f.relative(out), nil
}

// relative keeps the output lines that name something in the project folder, so
// what search and list print can be handed to read as is.
func (f *Folder) relative(out string) []string {
	var lines []string
	for _, line := range strings.Split(out, "\n") {
		if rel, ok := strings.CutPrefix(strings.TrimRight(line, "\r"), f.path+"/"); ok {
			lines = append(lines, rel)
		}
	}
	return lines
}

// Read returns a note's text. The file is looked up first because Obsidian
// reports a missing note with the same channel and status as a note's text.
func (f *Folder) Read(name string) (string, error) {
	rel, err := f.note(name)
	if err != nil {
		return "", err
	}
	if info, err := os.Stat(f.disk(rel)); err != nil || !info.Mode().IsRegular() {
		return "", fmt.Errorf("note not found in %s: %s", f.path, rel)
	}
	full := path.Join(f.path, rel)
	out, err := f.vault.raw("read", "path="+full)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(out) == fmt.Sprintf("Error: File %q not found.", full) {
		return "", fmt.Errorf("Obsidian has not indexed %s yet; try again in a moment", rel)
	}
	return out, nil
}

// inlineLimit keeps a note under Linux's 128 KiB cap for one argument.
const inlineLimit = 100 * 1024

// Create stores a new note byte for byte and returns its path. It never replaces
// a note: Obsidian would silently write "<name> 1.md" next to an existing one.
func (f *Folder) Create(name string, content []byte) (string, error) {
	rel, err := f.note(name)
	if err != nil {
		return "", err
	}
	target := f.disk(rel)
	if _, err := os.Lstat(target); err == nil {
		return "", fmt.Errorf("%s already exists; read it first, then create a new note or edit that one", rel)
	}
	full := path.Join(f.path, rel)
	args := []string{"create", "path=" + full}
	inline := inlineSafe(content)
	if inline {
		args = append(args, "content="+string(content))
	}
	out, err := f.vault.command(args...)
	var problem *Problem
	if errors.As(err, &problem) && problem.State == NotResponding {
		return "", &Problem{NotResponding, problem.Message + " The note may have been created, possibly without its text.",
			fmt.Sprintf("Look at %s in Obsidian before trying again.", full)}
	}
	if err != nil {
		return "", err
	}
	created, ok := strings.CutPrefix(strings.TrimSpace(out), "Created: ")
	if !ok {
		return "", fmt.Errorf("Obsidian did not confirm the new note: %s", strings.TrimSpace(out))
	}
	stored, err := os.Stat(target)
	if err != nil && created == full {
		return "", fmt.Errorf("Obsidian reported %q, but %s is not in the vault folder: %v", created, rel, err)
	}
	if created != full {
		// Same file under another spelling is fine; another file means Obsidian
		// numbered ours: a note with this name appeared meanwhile, or was deleted
		// on disk so recently that Obsidian still counts it.
		other, otherErr := os.Stat(filepath.Join(f.vault.Dir, filepath.FromSlash(created)))
		if err != nil || otherErr != nil || !os.SameFile(stored, other) {
			if !inline {
				return "", fmt.Errorf("Obsidian already had a note named %s; it created %s instead, without your text: delete it and create the note under another name", rel, created)
			}
			return "", fmt.Errorf("Obsidian already had a note named %s; it stored yours as %s", rel, created)
		}
	}
	if got, err := os.ReadFile(target); err == nil && bytes.Equal(got, content) {
		return rel, nil
	}
	// Obsidian already knows the note, so writing its file keeps the text exact
	// and visible to the next command.
	if err := os.WriteFile(target, content, 0o666); err != nil {
		return "", fmt.Errorf("%s was created, but its text could not be written: %w", rel, err)
	}
	return rel, nil
}

// inlineSafe reports whether content survives the content= parameter: Obsidian
// turns every \n and \t written as text into a control character, with no escape.
func inlineSafe(content []byte) bool {
	return len(content) <= inlineLimit &&
		!bytes.Contains(content, []byte(`\n`)) &&
		!bytes.Contains(content, []byte(`\t`)) &&
		!bytes.ContainsRune(content, 0)
}
