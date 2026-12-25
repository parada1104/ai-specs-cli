package config

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"ai-specs.dev/ai-specs/internal/toml"
)

// Surgical manifest writes: byte-exact ports of the python3 heredocs in
// lib/skills-add.sh, lib/recipe-remove.sh, and lib/skills-remove.sh, plus
// recipe-add.py's own write step (AppendRecipeSegments — literal append and
// parse-validate-and-restore, GO-20 U6b).
//
// All operations work on raw bytes and never re-serialize parsed TOML;
// internal/toml.Parse is used only for the valid→invalid validate-guard.
// All writes are atomic (temp file in the target's directory + rename),
// preserving the original file mode (0o7777 mask).

// segment is one block of the manifest: an optional header line plus every
// following line until the next header. The preamble before the first header
// is its own segment (no header). A header is a column-0 '[' line (the Python
// heredocs' rule) or an indented line that is a whole TOML table header, so an
// indented "  [other.table]" neighbour is never swallowed by the block above
// it (ROB-17).
type segment struct {
	header    string
	hasHeader bool
	lines     []string // includes the header line and each line's ending
}

// splitLinesKeepEnds ports Python str.splitlines(keepends=True): split on
// \n, \r\n, \r, \v, \f, \x1c-\x1e, NEL (U+0085), U+2028, U+2029, keeping
// each line's original ending. A file without a trailing newline keeps its
// final unterminated line.
func splitLinesKeepEnds(s string) []string {
	var lines []string
	start := 0
	i := 0
	runes := []rune(s)
	for i < len(runes) {
		r := runes[i]
		var end int
		switch r {
		case '\r':
			end = i + 1
			if end < len(runes) && runes[end] == '\n' {
				end++
			}
		case '\n', '\v', '\f', 0x1c, 0x1d, 0x1e, 0x85, '\u2028', '\u2029':
			end = i + 1
		default:
			i++
			continue
		}
		lines = append(lines, string(runes[start:end]))
		start = end
		i = end
	}
	if start < len(runes) {
		lines = append(lines, string(runes[start:]))
	}
	return lines
}

// tomlKeyPattern is one TOML key part: bare, basic-quoted or literal-quoted.
const tomlKeyPattern = `(?:[A-Za-z0-9_-]+|"(?:[^"\\\n]|\\.)*"|'[^'\n]*')`

// indentedHeaderRe matches a whole (possibly indented) [table] or
// [[array]] header line with an optional trailing comment.
var indentedHeaderRe = regexp.MustCompile(`^[ \t]*\[\[?[ \t]*` + tomlKeyPattern +
	`(?:[ \t]*\.[ \t]*` + tomlKeyPattern + `)*[ \t]*\]\]?[ \t]*(?:#.*)?\n?$`)

// splitSegments ports the heredocs' segmenter: a new segment begins at each
// line whose FIRST character is '[', and at each indented table header that
// sits outside a multi-line string or array value.
func splitSegments(content string) []segment {
	var segments []segment
	current := segment{}
	var value valueState
	for _, line := range splitLinesKeepEnds(content) {
		header := strings.HasPrefix(line, "[") || (value.topLevel() && indentedHeaderRe.MatchString(line))
		if header {
			value = valueState{}
		} else {
			value.scan(line)
		}
		if header {
			if len(current.lines) > 0 || current.hasHeader {
				segments = append(segments, current)
			}
			current = segment{header: line, hasHeader: true, lines: []string{line}}
		} else {
			current.lines = append(current.lines, line)
		}
	}
	if len(current.lines) > 0 || current.hasHeader {
		segments = append(segments, current)
	}
	return segments
}

// valueState tracks whether a line continues a value: an open multi-line
// string (its delimiter) or an open array (bracket depth).
type valueState struct {
	multiline string
	depth     int
}

func (v valueState) topLevel() bool { return v.multiline == "" && v.depth == 0 }

// scan advances the state over one non-header line.
func (v *valueState) scan(line string) {
	for i := 0; i < len(line); i++ {
		if v.multiline != "" {
			if v.multiline == `"""` && line[i] == '\\' {
				i++ // an escaped character never closes a basic string
			} else if strings.HasPrefix(line[i:], v.multiline) {
				i += 2 // the delimiter's last quote
				// up to two more quotes still belong to the string's content
				for extra := 0; extra < 2 && i+1 < len(line) && line[i+1] == v.multiline[0]; extra++ {
					i++
				}
				v.multiline = ""
			}
			continue
		}
		switch c := line[i]; c {
		case '#':
			return
		case '[':
			v.depth++
		case ']':
			if v.depth > 0 {
				v.depth--
			}
		case '"', '\'':
			delim := strings.Repeat(string(c), 3)
			if strings.HasPrefix(line[i:], delim) {
				v.multiline = delim
				i += 2
				continue
			}
			// single-line string: skip to its unescaped closing quote
			for i++; i < len(line) && line[i] != c; i++ {
				if c == '"' && line[i] == '\\' {
					i++
				}
			}
		}
	}
}

// joinSegments reassembles content from remaining segments, verbatim.
func joinSegments(segments []segment) string {
	var sb strings.Builder
	for _, seg := range segments {
		for _, line := range seg.lines {
			sb.WriteString(line)
		}
	}
	return sb.String()
}

// guardValidToInvalid refuses a write that regresses a valid manifest into
// an invalid one. A manifest that is ALREADY invalid may still be edited
// (frozen parity contract): only the valid→invalid regression is guarded.
// The error text mirrors the heredocs; the embedded parse-error detail is
// diagnostic (ADR 0002).
func guardValidToInvalid(original, newContent, errPrefix string) error {
	if _, err := toml.Parse([]byte(original)); err != nil {
		return nil // already invalid — guard does not fire
	}
	if _, err := toml.Parse([]byte(newContent)); err != nil {
		return fmt.Errorf("%s%s", errPrefix, err)
	}
	return nil
}

// readManifestText ports pathlib.Path.read_text's universal-newline
// translation: \r\n and lone \r become \n in memory before any
// segmentation — including inside multi-line string values. This is why a
// CRLF manifest round-tripped through a write op comes out LF-normalized,
// mirroring the python3 heredocs byte-for-byte.
func readManifestText(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	s := strings.ReplaceAll(string(data), "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n"), nil
}

// RestoreManifest atomically replaces the manifest at path with content,
// preserving its mode and a final-component symlink. It is the rollback writer
// for callers that registered something and must undo it.
func RestoreManifest(path string, content []byte) error {
	return atomicWrite(path, string(content))
}

// atomicWrite replaces path with content via a temp file in the target's
// parent directory + rename, preserving the original file mode (0o7777
// mask, mirroring mkstemp + chmod + os.replace in the heredocs).
func atomicWrite(path, content string) error {
	// Resolve a symlinked manifest to its target: renaming a temp file over the
	// path would replace the link with a regular file. Only the final component
	// is checked; a symlinked parent directory still routes the rename through
	// the real directory on its own.
	target := path
	if fi, err := os.Lstat(path); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		resolved, rerr := filepath.EvalSymlinks(path)
		if rerr != nil {
			return rerr
		}
		target = resolved
	}

	var mode os.FileMode = 0o644
	if info, err := os.Stat(target); err == nil {
		m := info.Mode()
		mode = m.Perm() | m&(os.ModeSetuid|os.ModeSetgid|os.ModeSticky)
		// Refuse to overwrite a manifest nobody can write: temp + rename would
		// bypass the mode the user set. The test is every write bit, because that
		// is what the message claims — a manifest whose write bit sits on group
		// or other is writable by the rename, so refusing it would be a false
		// refusal. Root ignores the bit, so skip there.
		if m.Perm()&0o222 == 0 && os.Geteuid() != 0 {
			return fmt.Errorf("refusing to overwrite read-only manifest %s: %w", path, os.ErrPermission)
		}
	}
	f, err := os.CreateTemp(filepath.Dir(target), ".ai-specs.toml.*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	if _, err := f.WriteString(content); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Chmod(tmp, mode); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, target); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// AppendDepsBlock is the port of the skills-add.sh heredoc: append a
// rendered [[deps]] block at EOF. Values are rendered with the heredoc's
// s() (backslash-then-quote escaping). Like the Python original, this does
// NO validation — its non-validation is recorded-defect behavior and is
// mirrored, not fixed.
func AppendDepsBlock(manifestPath, depID, url, subdir, scopeCSV, trigger, license, attribution, ref string) (string, error) {
	s := func(x string) string {
		return `"` + strings.ReplaceAll(strings.ReplaceAll(x, `\`, `\\`), `"`, `\"`) + `"`
	}

	var scopes []string
	for _, x := range strings.Split(scopeCSV, ",") {
		if x = strings.TrimSpace(x); x != "" {
			scopes = append(scopes, x)
		}
	}
	if len(scopes) == 0 {
		scopes = []string{"root"}
	}
	scopeParts := make([]string, len(scopes))
	for i, x := range scopes {
		scopeParts[i] = s(x)
	}

	block := []string{"", "[[deps]]"}
	block = append(block, "id = "+s(depID))
	block = append(block, "source = "+s(url))
	if subdir != "" {
		block = append(block, "path = "+s(subdir))
	}
	block = append(block, "scope = ["+strings.Join(scopeParts, ", ")+"]")
	if trigger != "" {
		block = append(block, "auto_invoke = ["+s(trigger)+"]")
	}
	if license != "" {
		block = append(block, "license = "+s(license))
	}
	if attribution != "" {
		block = append(block, "vendor_attribution = "+s(attribution))
	}
	if ref != "" {
		block = append(block, "ref = "+s(ref))
	}
	block = append(block, "")

	text, err := readManifestText(manifestPath)
	if err != nil {
		return "", err
	}
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	newContent := text + strings.Join(block, "\n")
	if err := atomicWrite(manifestPath, newContent); err != nil {
		return "", err
	}
	return fmt.Sprintf("  ✓ appended [[deps]] for '%s' to %s", depID, manifestPath), nil
}

// RemoveRecipeSegments is the port of the recipe-remove.sh heredoc: remove
// ALL [recipes.<id>] / [recipes.<id>.*] segments, the id bare or quoted and
// the header possibly indented. When no segment matches, the file is
// untouched. Over a valid manifest the parsed result must equal the original
// without recipes.<id>; otherwise nothing is written.
func RemoveRecipeSegments(manifestPath, recipeID string) (int, string, error) {
	return removeRecipeSegments(manifestPath, recipeID, false)
}

// RemoveRetiredRecipeSegments is RemoveRecipeSegments for a recipe sync retires
// without the user asking. It also drops each [[bindings]] entry naming the
// recipe, which binding resolution would refuse as an unknown recipe, and keeps
// every full-line comment under the removed headers, because it may describe the
// next section or be a user's note.
func RemoveRetiredRecipeSegments(manifestPath, recipeID string) (int, string, error) {
	return removeRecipeSegments(manifestPath, recipeID, true)
}

func removeRecipeSegments(manifestPath, recipeID string, retired bool) (int, string, error) {
	original, err := readManifestText(manifestPath)
	if err != nil {
		return 0, "", err
	}
	segments := splitSegments(original)

	id := regexp.QuoteMeta(recipeID)
	pattern := regexp.MustCompile(`^\s*\[\s*(?:recipes|"recipes"|'recipes')\s*\.\s*(?:` +
		id + `|"` + id + `"|'` + id + `')(\s*[.\]]|\s*$)`)
	var targets []int
	for i, seg := range segments {
		if !seg.hasHeader {
			continue
		}
		// TOML allows comments: [recipes.foo] # comment
		if pattern.MatchString(strings.TrimSpace(seg.header)) ||
			retired && bindingsHeaderRe.MatchString(seg.header) && segmentNamesRecipe(seg.lines, recipeID) {
			targets = append(targets, i)
		}
	}
	if len(targets) == 0 {
		return 0, "", fmt.Errorf("  ✗ recipe '%s' not found in %s", recipeID, manifestPath)
	}

	drop := make(map[int]bool, len(targets))
	for _, i := range targets {
		drop[i] = true
	}
	remaining := make([]segment, 0, len(segments)-len(targets))
	for i, seg := range segments {
		if !drop[i] {
			remaining = append(remaining, seg)
		} else if retired {
			remaining = append(remaining, segment{lines: segmentComments(seg)})
		}
	}
	newContent := joinSegments(remaining)

	if err := guardValidToInvalid(string(original), newContent,
		fmt.Sprintf("ERROR: removing recipe '%s' would produce invalid TOML: ", recipeID)); err != nil {
		return 0, "", err
	}
	if !removesOnlyRecipe(original, newContent, recipeID, retired) {
		return 0, "", fmt.Errorf("ERROR: removing recipe '%s' would change content outside it; edit %s by hand", recipeID, manifestPath)
	}
	if err := atomicWrite(manifestPath, newContent); err != nil {
		return 0, "", err
	}
	return len(targets), fmt.Sprintf("  ✓ removed %d section(s) for recipe '%s' from %s", len(targets), recipeID, manifestPath), nil
}

// optionalPlaceholderRe matches the commented key `recipe add` writes for an
// optional config field (renderRecipeSection): ai-specs wrote it, not the user.
var optionalPlaceholderRe = regexp.MustCompile(`^# [A-Za-z0-9_-]+ = ""  # optional\s*$`)

// segmentComments returns the full-line comments of a segment body, each run of
// blank lines between them collapsed to one. A '#' line inside a multi-line value
// is content, not a comment.
func segmentComments(seg segment) []string {
	var kept []string
	var value valueState
	blank := "" // the pending blank line, written only between kept comments or after the last
	for _, line := range seg.lines[1:] {
		trimmed := strings.TrimSpace(line)
		switch {
		case !value.topLevel():
		case trimmed == "":
			if len(kept) > 0 {
				blank = line
			}
			continue
		case strings.HasPrefix(trimmed, "#"):
			if optionalPlaceholderRe.MatchString(line) {
				continue
			}
			if blank != "" {
				kept = append(kept, blank)
			}
			kept, blank = append(kept, line), ""
			continue
		}
		value.scan(line)
	}
	if blank != "" {
		kept = append(kept, blank)
	}
	return kept
}

// bindingsHeaderRe matches a [[bindings]] header line.
var bindingsHeaderRe = regexp.MustCompile(`^\s*\[\[\s*bindings\s*\]\]`)

// bindingsWithout returns the parsed [[bindings]] entries that do not name
// recipeID.
func bindingsWithout(bindings any, recipeID string) []any {
	kept := []any{}
	add := func(m map[string]any) {
		if m["recipe"] != recipeID {
			kept = append(kept, m)
		}
	}
	switch list := bindings.(type) {
	case []any:
		for _, item := range list {
			if m, ok := item.(map[string]any); ok {
				add(m)
			} else {
				kept = append(kept, item)
			}
		}
	case []map[string]any:
		for _, m := range list {
			add(m)
		}
	}
	return kept
}

// removesOnlyRecipe reports whether newContent parses to original without
// recipes.<id> (an emptied [recipes] table and an absent one are the same) and,
// for a retired recipe, without the bindings naming it.
// An unparsable original keeps the heredoc contract: it is not checked.
func removesOnlyRecipe(original, newContent, recipeID string, retired bool) bool {
	before, err := toml.Parse([]byte(original))
	if err != nil {
		return true
	}
	after, err := toml.Parse([]byte(newContent))
	if err != nil {
		return false
	}
	want, got := before.Any(), after.Any()
	if recipes, ok := want["recipes"].(map[string]any); ok {
		delete(recipes, recipeID)
	}
	if retired && !reflect.DeepEqual(bindingsWithout(want["bindings"], recipeID), bindingsWithout(got["bindings"], "")) {
		return false
	}
	for _, doc := range []map[string]any{want, got} {
		if retired {
			delete(doc, "bindings")
		}
		if recipes, ok := doc["recipes"].(map[string]any); ok && len(recipes) == 0 {
			delete(doc, "recipes")
		}
	}
	return reflect.DeepEqual(want, got)
}

// RemoveDepSegment is the port of the skills-remove.sh heredoc: delete the
// FIRST [[deps]] segment whose id line matches the target depID. When no
// segment matches, the file is untouched.
func RemoveDepSegment(manifestPath, depID string) (string, error) {
	original, err := readManifestText(manifestPath)
	if err != nil {
		return "", err
	}
	segments := splitSegments(original)

	idRe := regexp.MustCompile(`(?m)^\s*id\s*=\s*"` + regexp.QuoteMeta(depID) + `"\s*$`)
	targetIdx := -1
	for i, seg := range segments {
		if !seg.hasHeader {
			continue
		}
		// TOML allows inline comments after section headers: [[deps]] # comment
		if !strings.HasPrefix(strings.TrimSpace(seg.header), "[[deps]]") {
			continue
		}
		if idRe.MatchString(joinSegments([]segment{seg})) {
			targetIdx = i
			break
		}
	}
	if targetIdx < 0 {
		return "", fmt.Errorf("  ✗ dep '%s' not found in %s", depID, manifestPath)
	}

	remaining := make([]segment, 0, len(segments)-1)
	for i, seg := range segments {
		if i != targetIdx {
			remaining = append(remaining, seg)
		}
	}
	newContent := joinSegments(remaining)

	if err := guardValidToInvalid(string(original), newContent,
		fmt.Sprintf("ERROR: removing skill '%s' would produce invalid TOML: ", depID)); err != nil {
		return "", err
	}
	if err := atomicWrite(manifestPath, newContent); err != nil {
		return "", err
	}
	return fmt.Sprintf("  ✓ removed [[deps]] '%s' from %s", depID, manifestPath), nil
}

// RecipeConfigField is one [config.<key>] placeholder line of the
// [recipes.<id>.config] block `recipe add` appends: the CLI converts the
// parsed schema field (internal/schema owns that read, S6) and this file
// owns the rendering, so the appended bytes have exactly one author — no
// second writer in the CLI package.
type RecipeConfigField struct {
	Key      string
	Required bool
	// Default is field.default; nil mirrors `default is None` (TOML has no
	// null, so an absent default and a nil default are the same fact).
	Default any
}

// AppendRecipeSegments is the port of recipe-add.py's write step: the
// literal append at EOF of "\n[recipes.<id>]\nenabled = true\n" plus the
// [recipes.<id>.config] placeholder block (keys in Python's sorted() order;
// required → `key = ""  # REQUIRED`, a default → key = toml_value(default),
// otherwise the commented `# key = ""  # optional` line — required WINS
// over a default, exactly what the if/elif chain decides), followed by the
// parity contract §3 (docs/go-migration-parity-contract.md)
// parse-validate-and-restore: the appended text is written atomically,
// validated, and on failure the ORIGINAL text is restored atomically with
// recipe-add.py's frozen guard message — including the universal-newline
// normalization Path.read_text / write_text(original_text) leave behind, so
// a malformed append never survives as the manifest.
//
// Unlike guardValidToInvalid this guard is UNCONDITIONAL: recipe-add.py
// tomllib.loads the appended text whatever the base looks like (an
// already-invalid base still refuses — test_recipe_add's rollback fixture),
// which is why the remove heredocs' shared guard is not reused here (S6: one
// grader per behaviour).
func AppendRecipeSegments(manifestPath, recipeID string, fields []RecipeConfigField) error {
	original, err := readManifestText(manifestPath)
	if err != nil {
		return err
	}
	block, err := renderRecipeSection(recipeID, fields)
	if err != nil {
		// A default toml_value cannot serialize: Python raises its TypeError
		// at the same site, before anything is written.
		return err
	}
	text := original
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	text += block
	if err := atomicWrite(manifestPath, text); err != nil {
		return err
	}
	if _, perr := toml.Parse([]byte(text)); perr != nil {
		// Restore the original text (the normalized copy recipe-add.py
		// holds), so the refusal leaves the manifest exactly where it was.
		if rerr := atomicWrite(manifestPath, original); rerr != nil {
			return fmt.Errorf("adding '%s' would produce an invalid TOML manifest, and restoring the original failed: %w", recipeID, rerr)
		}
		return fmt.Errorf("Error: adding '%s' would produce an invalid TOML manifest (%s). ai-specs.toml was not modified.", recipeID, perr)
	}
	return nil
}

// renderRecipeSection builds recipe-add.py's section string: the enabled
// block, then — only when the recipe declares config fields (has_config is
// `bool(config_schema.fields)`) — the placeholder table with the keys
// sorted the way Python's sorted() orders them.
func renderRecipeSection(recipeID string, fields []RecipeConfigField) (string, error) {
	var sb strings.Builder
	sb.WriteString("\n[recipes." + recipeID + "]\nenabled = true\n")
	if len(fields) == 0 {
		return sb.String(), nil
	}
	ordered := make([]RecipeConfigField, len(fields))
	copy(ordered, fields)
	slices.SortFunc(ordered, func(a, b RecipeConfigField) int {
		return strings.Compare(a.Key, b.Key)
	})
	sb.WriteString("\n[recipes." + recipeID + ".config]\n")
	for _, f := range ordered {
		switch {
		case f.Required:
			sb.WriteString(f.Key + " = \"\"  # REQUIRED\n")
		case f.Default != nil:
			v, err := toml.TOMLValue(f.Default)
			if err != nil {
				return "", err
			}
			sb.WriteString(f.Key + " = " + v + "\n")
		default:
			sb.WriteString("# " + f.Key + " = \"\"  # optional\n")
		}
	}
	return sb.String(), nil
}

// VCSRecipeID is the one VCS/PR recipe; its provider is a config key.
const VCSRecipeID = "vcs-flow"

// vcsRetiredRecipes maps each retired VCS recipe id to the provider it named and
// the base_branch default it applied, so a section that never set base_branch
// keeps its base after the rewrite.
var vcsRetiredRecipes = []retiredProviderRecipe{
	{"git-pr-flow", "github", [][2]string{{"base_branch", "main"}}},
	{"gitlab-mr-flow", "gitlab", [][2]string{{"base_branch", "development"}}},
	{"bitbucket-pr-flow", "bitbucket", [][2]string{{"base_branch", "development"}}},
}

// retiredProviderRecipe is one retired recipe id folded into a provider-bound
// recipe: the provider its id named, and the config defaults it applied, so a
// section that never set one keeps its value after the rewrite.
type retiredProviderRecipe struct {
	id, provider string
	defaults     [][2]string
}

// renameBindingRecipe returns bindings (as toml.Table.Any renders them) with every
// recipe = from replaced by to; anything that is not a list of tables is returned as is.
func renameBindingRecipe(bindings any, from, to string) any {
	rename := func(m map[string]any) {
		if m["recipe"] == from {
			m["recipe"] = to
		}
	}
	switch list := bindings.(type) {
	case []any:
		for _, item := range list {
			if m, ok := item.(map[string]any); ok {
				rename(m)
			}
		}
	case []map[string]any:
		for _, m := range list {
			rename(m)
		}
	}
	return bindings
}

// MigrateVCSRecipe rewrites one retired VCS recipe section
// ([recipes.git-pr-flow], [recipes.gitlab-mr-flow] or
// [recipes.bitbucket-pr-flow]) to [recipes.vcs-flow] with provider set to the
// provider the old id named. Every other key, sub-table and comment is kept
// verbatim; the new table is parsed and compared with the expected one before
// anything is written. It returns the migrated old id and its provider, or ""
// when there is nothing to migrate. A manifest that declares vcs-flow next to an
// old id, or two old ids, is refused and left untouched.
func MigrateVCSRecipe(manifestPath string) (oldID, provider string, err error) {
	return migrateProviderRecipe(manifestPath, VCSRecipeID, vcsRetiredRecipes)
}

// ProviderMigration records one retired-recipe migration applied to ai-specs.toml.
type ProviderMigration struct {
	OldID    string
	Provider string
}

// MigrateVCSAndTrackerRecipes plans both VCS and tracker retired-recipe
// migrations in memory and writes manifestPath once only if both succeed.
// If either migration refuses, manifestPath is left byte-for-byte intact.
func MigrateVCSAndTrackerRecipes(manifestPath string) (vcs, tracker ProviderMigration, err error) {
	original, err := readManifestText(manifestPath)
	if err != nil {
		return ProviderMigration{}, ProviderMigration{}, err
	}
	afterVCS, vcsOldID, vcsProvider, err := planProviderRecipeMigration(original, VCSRecipeID, vcsRetiredRecipes)
	if err != nil {
		return ProviderMigration{}, ProviderMigration{}, err
	}
	afterTracker, trkOldID, trkProvider, err := planProviderRecipeMigration(afterVCS, TrackerRecipeID, trackerRetiredRecipes)
	if err != nil {
		return ProviderMigration{}, ProviderMigration{}, err
	}
	if vcsOldID != "" || trkOldID != "" {
		if err := atomicWrite(manifestPath, afterTracker); err != nil {
			return ProviderMigration{}, ProviderMigration{}, err
		}
	}
	return ProviderMigration{OldID: vcsOldID, Provider: vcsProvider},
		ProviderMigration{OldID: trkOldID, Provider: trkProvider}, nil
}

// migrateProviderRecipe rewrites the one declared retired section of retired to
// [recipes.<newID>] with provider set to the provider the old id named, plus the
// retired id's defaults the old config did not set. See MigrateVCSRecipe.
func migrateProviderRecipe(manifestPath, newID string, retired []retiredProviderRecipe) (oldID, provider string, err error) {
	original, err := readManifestText(manifestPath)
	if err != nil {
		return "", "", err
	}
	newContent, oldID, provider, err := planProviderRecipeMigration(original, newID, retired)
	if err != nil || oldID == "" {
		return oldID, provider, err
	}
	if err := atomicWrite(manifestPath, newContent); err != nil {
		return "", "", err
	}
	return oldID, provider, nil
}

// planProviderRecipeMigration validates and computes the rewritten manifest
// text in memory without touching disk. When no retired section is declared,
// it returns original, "", "", nil.
func planProviderRecipeMigration(original, newID string, retired []retiredProviderRecipe) (newContent, oldID, provider string, err error) {
	manifest, err := toml.Parse([]byte(original))
	if err != nil {
		return "", "", "", err
	}
	recipes, ok := manifest.Table("recipes")
	if !ok || recipes == nil {
		return original, "", "", nil
	}
	var present []int
	for i, r := range retired {
		if _, ok := recipes.Get(r.id); ok {
			present = append(present, i)
		}
	}
	if len(present) == 0 {
		return original, "", "", nil
	}
	if _, ok := recipes.Get(newID); ok {
		return "", "", "", fmt.Errorf("declares both [recipes.%s] and [recipes.%s]; keep one and remove the other by hand. ai-specs.toml was not modified.", retired[present[0]].id, newID)
	}
	if len(present) > 1 {
		return "", "", "", fmt.Errorf("declares both [recipes.%s] and [recipes.%s]; keep one provider recipe and remove the other by hand. ai-specs.toml was not modified.", retired[present[0]].id, retired[present[1]].id)
	}
	old := retired[present[0]]
	oldTable, ok := recipes.Table(old.id)
	if !ok || oldTable == nil {
		value, _ := recipes.Get(old.id)
		return "", "", "", fmt.Errorf("[recipes.%s] is not a table (found %T); fix or remove it by hand. ai-specs.toml was not modified.", old.id, value)
	}
	var missing [][2]string
	oldCfg, _ := oldTable.Table("config")
	if oldCfg != nil {
		if _, ok := oldCfg.Get("provider"); ok {
			return "", "", "", fmt.Errorf("[recipes.%s.config] already sets provider; the provider comes from the recipe id, so remove that key by hand. ai-specs.toml was not modified.", old.id)
		}
	}
	for _, kv := range old.defaults {
		if oldCfg != nil {
			if _, ok := oldCfg.Get(kv[0]); ok {
				continue
			}
		}
		missing = append(missing, kv)
	}

	// Rename every [recipes.<old>] and [recipes.<old>.*] header; add the provider
	// key at the top of the config table, or a new config table at EOF.
	// [[recipes.<old>.…]] array-of-tables sub-headers (e.g. reconcile.expectations) are rewritten too.
	headerRe := regexp.MustCompile(`^(\s*\[\[?\s*recipes\s*\.\s*)` + regexp.QuoteMeta(old.id) + `(\s*[.\]])`)
	configRe := regexp.MustCompile(`^\s*\[\s*recipes\s*\.\s*` + regexp.QuoteMeta(old.id) + `\s*\.\s*config\s*\]`)
	// An explicit [[bindings]] entry naming the old id is rewritten too, so the
	// binding keeps resolving to the renamed recipe.
	bindingRe := regexp.MustCompile(`^(\s*recipe\s*=\s*["'])` + regexp.QuoteMeta(old.id) + `(["'])`)
	bindingsHeaderRe := regexp.MustCompile(`^\s*\[\[\s*bindings\s*\]\]`)
	setLines := "provider = \"" + old.provider + "\"\n"
	for _, kv := range missing {
		setLines += kv[0] + " = \"" + kv[1] + "\"\n"
	}
	var sb strings.Builder
	hasConfig := false
	for _, seg := range splitSegments(original) {
		inBindings := seg.hasHeader && bindingsHeaderRe.MatchString(seg.header)
		for i, line := range seg.lines {
			if i == 0 && seg.hasHeader {
				isConfig := configRe.MatchString(line)
				line = headerRe.ReplaceAllString(line, "${1}"+newID+"${2}")
				sb.WriteString(line)
				if isConfig {
					hasConfig = true
					if !strings.HasSuffix(line, "\n") {
						sb.WriteString("\n")
					}
					sb.WriteString(setLines)
				}
				continue
			}
			if inBindings {
				line = bindingRe.ReplaceAllString(line, "${1}"+newID+"${2}")
			}
			sb.WriteString(line)
		}
	}
	if !hasConfig {
		text := sb.String()
		if !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		sb.Reset()
		sb.WriteString(text + "\n[recipes." + newID + ".config]\n" + setLines)
	}
	newContent = sb.String()

	parsed, err := toml.Parse([]byte(newContent))
	if err != nil {
		return "", "", "", fmt.Errorf("the rewrite would produce invalid TOML (%v). ai-specs.toml was not modified.", err)
	}
	newRecipes, ok := parsed.Table("recipes")
	if !ok || newRecipes == nil {
		return "", "", "", fmt.Errorf("the rewrite lost [recipes]. ai-specs.toml was not modified.")
	}
	if _, stillOld := newRecipes.Get(old.id); stillOld {
		return "", "", "", fmt.Errorf("the rewrite still declares [recipes.%s]. ai-specs.toml was not modified.", old.id)
	}
	// Every binding that named the old id must name newID and every other binding
	// must be unchanged; a binding the line rewrite missed fails here, before writing.
	wantBindings := renameBindingRecipe(manifest.Any()["bindings"], old.id, newID)
	if !reflect.DeepEqual(parsed.Any()["bindings"], wantBindings) {
		return "", "", "", fmt.Errorf("the rewrite would leave [[bindings]] naming %s or change another binding; fix the bindings by hand. ai-specs.toml was not modified.", old.id)
	}
	want := oldTable.Any()
	cfg := map[string]any{}
	if oldCfg, ok := want["config"].(map[string]any); ok {
		cfg = oldCfg
	}
	cfg["provider"] = old.provider
	for _, kv := range missing {
		cfg[kv[0]] = kv[1]
	}
	want["config"] = cfg
	got, ok := newRecipes.Table(newID)
	if !ok || got == nil || !reflect.DeepEqual(got.Any(), want) {
		return "", "", "", fmt.Errorf("the rewrite would change [recipes.%s] beyond the provider key. ai-specs.toml was not modified.", newID)
	}
	return newContent, old.id, old.provider, nil
}
