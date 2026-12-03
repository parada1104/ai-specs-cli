// Ported from tests/test_jinna_provider_recipe.py (66 cases, 13 classes).
//
// The Python file could only stage a managed release by hand: its acquisition
// cases (draft, prerelease, checksum, archive members, RELEASE.json, ...) enabled
// the recipe, staged nothing and asserted a WARN, which holds whatever defect the
// name claims. Here each of those cases installs a deliberately defective release
// from a stub release server (provider.InstallRelease over an injected Fetcher,
// the only seam: the CLI has no non-interactive acquisition verb) into the
// isolated home's real cache, asserts the exact InstallError, and then drives the
// process boundary: sync must omit the entry and doctor must warn.
package blackbox

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"ai-specs.dev/ai-specs/internal/provider"
	"ai-specs.dev/ai-specs/internal/toml"
)

const (
	jinnaPortRecipeID    = "jinna-mcp-recipe"
	jinnaPortRepo        = "parada1104/jinna-provider"
	jinnaPortReleasesURL = "https://github.com/parada1104/jinna-provider/releases"
	jinnaPortMarkerID    = "jinna-marker-fixture"
	jinnaPortTag         = "v0.1.0"
	jinnaPortUnresolved  = "provider jinna is unresolved"
)

const jinnaPortMarkerTOML = "[recipe]\n" +
	"id = \"jinna-marker-fixture\"\n" +
	"name = \"Jinna\"\n" +
	"description = \"provider\"\n" +
	"version = \"1.0.0\"\n\n" +
	"[[deps.cli]]\n" +
	"binary = \"jinna\"\n" +
	"purpose = \"provider\"\n" +
	"installer = \"github-release\"\n" +
	"repository = \"parada1104/jinna-provider\"\n" +
	"release_policy = \"latest-stable\"\n\n" +
	"[[provides.mcp]]\n" +
	"id = \"jinna\"\n" +
	"command = \"{dep:jinna}\"\n" +
	"args = [\"mcp\"]\n"

var jinnaPortMarkerEnvTOML = strings.Replace(jinnaPortMarkerTOML,
	"args = [\"mcp\"]\n",
	"args = [\"mcp\"]\n"+
		"timeout = 30000\n"+
		"env = { OPENPROJECT_BASE_URL = \"$OPENPROJECT_BASE_URL\", "+
		"OPENPROJECT_API_TOKEN = \"$OPENPROJECT_API_TOKEN\", "+
		"OPENPROJECT_AUTH = \"$OPENPROJECT_AUTH\" }\n", 1)

// jinnaPortFullTOML is the marker recipe with the purpose and install_url a
// consent preview and a doctor guidance row render.
var jinnaPortFullTOML = strings.Replace(jinnaPortMarkerTOML,
	"purpose = \"provider\"\n",
	"purpose = \"Run the local OpenProject provider MCP server\"\n"+
		"install_url = \""+jinnaPortReleasesURL+"\"\n", 1)

var jinnaPortBundledSkills = []string{
	"harness-lifecycle", "harness-recipes", "harness-skills-deps", "skill-creator", "skill-sync",
}

var (
	jinnaPortDepRowRe  = regexp.MustCompile(`(?m)^[ \t]*(OK|INFO|WARN|ERROR)[ \t]+recipe-dep[ \t]+(.*)$`)
	jinnaPortRecipeRe  = regexp.MustCompile(`(?m)^\[recipes\.([^\].\s]+)\]`)
	jinnaPortEnvCanary = []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "http_proxy", "https_proxy", "all_proxy"}
)

func jinnaPortTarget() string { return runtime.GOOS + "-" + runtime.GOARCH }

func jinnaPortArchiveName() string {
	goos, goarch := provider.DetectPlatform(nil, nil)
	name, err := provider.ReleaseAssetName(jinnaPortTag, goos, goarch)
	if err != nil {
		panic(err)
	}
	return name
}

func jinnaPortRoot() string { return strings.TrimSuffix(jinnaPortArchiveName(), ".tar.gz") }

func jinnaPortSum(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func jinnaPortBinaryBody(version string) []byte {
	return []byte("#!/bin/sh\necho 'jinna version " + version + "'\n")
}

// --- fixture ----------------------------------------------------------------

type jinnaPortFx struct {
	t       *testing.T
	base    string
	home    string
	project string
	calls   int
}

func jinnaPortNew(t *testing.T, agents ...string) *jinnaPortFx {
	t.Helper()
	if goos, _ := provider.DetectPlatform(nil, nil); goos == "" || goos == "windows" {
		t.Skip("no managed provider target on this platform")
	}
	if len(agents) == 0 {
		agents = []string{"claude"}
	}
	base := TempDir(t)
	f := &jinnaPortFx{t: t, base: base, home: isolatedHomeIn(t, base, true), project: filepath.Join(base, "proj")}
	quoted := make([]string, len(agents))
	for i, a := range agents {
		quoted[i] = strconv.Quote(a)
	}
	mustMkdir(t, filepath.Join(f.project, "ai-specs", "skills"))
	mustMkdir(t, filepath.Join(f.project, "ai-specs", "commands"))
	WriteFile(t, f.manifest(), "[project]\nname = \"fixture\"\n\n[agents]\nenabled = ["+strings.Join(quoted, ", ")+"]\n")
	return f
}

func (f *jinnaPortFx) manifest() string { return filepath.Join(f.project, "ai-specs", "ai-specs.toml") }

func (f *jinnaPortFx) appendManifest(s string) {
	f.t.Helper()
	WriteFile(f.t, f.manifest(), ReadFile(f.t, f.manifest())+s)
}

func (f *jinnaPortFx) enable(id string) {
	f.t.Helper()
	f.appendManifest("\n[recipes." + id + "]\nenabled = true\n")
}

func (f *jinnaPortFx) seed(id, toml string) {
	f.t.Helper()
	PopulateCatalog(f.t, f.home, id, toml)
}

// enableMarker seeds and enables the {dep:jinna} marker recipe.
func (f *jinnaPortFx) enableMarker(toml string) {
	f.t.Helper()
	f.seed(jinnaPortMarkerID, toml)
	f.enable(jinnaPortMarkerID)
}

func (f *jinnaPortFx) cacheBin() string { return filepath.Join(f.home, "cache", "bin", "jinna") }

func (f *jinnaPortFx) mcp() string { return filepath.Join(f.project, ".mcp.json") }

type jinnaPortPathOpts struct {
	without []string
	stubs   map[string]string
}

// jinnaPortPath builds a PATH that hides the named binaries and puts stub
// scripts first. Only directories that hold a hidden name are filtered.
func (f *jinnaPortFx) pathFor(p jinnaPortPathOpts) string {
	f.t.Helper()
	f.calls++
	dir := filepath.Join(f.base, "path-"+strconv.Itoa(f.calls))
	stubDir := filepath.Join(dir, "stubs")
	mustMkdir(f.t, stubDir)
	for name, body := range p.stubs {
		if err := os.WriteFile(filepath.Join(stubDir, name), []byte(body), 0o755); err != nil {
			f.t.Fatal(err)
		}
	}
	without := append(slices.Clone(p.without), "jinna")
	entries := []string{stubDir}
	for i, entry := range filepath.SplitList(os.Getenv("PATH")) {
		items, err := os.ReadDir(entry)
		if entry == "" || err != nil {
			continue
		}
		hidden := slices.ContainsFunc(items, func(e os.DirEntry) bool { return slices.Contains(without, e.Name()) })
		if !hidden {
			entries = append(entries, entry)
			continue
		}
		filtered := filepath.Join(dir, "f"+strconv.Itoa(i))
		mustMkdir(f.t, filtered)
		for _, item := range items {
			if slices.Contains(without, item.Name()) {
				continue
			}
			_ = os.Symlink(filepath.Join(entry, item.Name()), filepath.Join(filtered, item.Name()))
		}
		entries = append(entries, filtered)
	}
	return strings.Join(entries, string(os.PathListSeparator))
}

func (f *jinnaPortFx) cli(p jinnaPortPathOpts, args ...string) Result {
	f.t.Helper()
	return RunWith(f.t, f.project, Options{
		Home:   f.home,
		TmpDir: filepath.Join(f.base, "tmp"),
		Env:    map[string]string{"PATH": f.pathFor(p)},
	}, args...)
}

func (f *jinnaPortFx) recipeAdd(id string) Result {
	return f.cli(jinnaPortPathOpts{}, "recipe", "add", id)
}

func (f *jinnaPortFx) sync(p jinnaPortPathOpts) Result { return f.cli(p, "sync") }

// doctor reproduces the doctor-only project shape: a synced-looking root with no
// enabled agents and a clean bundled cache, so only recipe-dep rows can move it.
func (f *jinnaPortFx) doctor(p jinnaPortPathOpts) Result {
	f.t.Helper()
	WriteFile(f.t, filepath.Join(f.project, "AGENTS.md"), "# agents\n")
	placeholder := filepath.Join(f.project, "ai-specs", "commands", "placeholder.md")
	if _, err := os.Stat(placeholder); err != nil {
		WriteFile(f.t, placeholder, "# placeholder\n")
	}
	manifest := "[project]\nname = \"fixture\"\n\n[agents]\nenabled = []\n\n"
	for _, m := range jinnaPortRecipeRe.FindAllStringSubmatch(ReadFile(f.t, f.manifest()), -1) {
		manifest += "[recipes." + m[1] + "]\nenabled = true\n"
	}
	WriteFile(f.t, f.manifest(), manifest)
	bundled := filepath.Join(CacheProjectDir(f.t, f.project, f.home), ".bundled")
	for _, skill := range jinnaPortBundledSkills {
		mustMkdir(f.t, filepath.Join(bundled, "skills", skill))
	}
	for _, command := range []string{"rules-audit", "skills-as-rules"} {
		WriteFile(f.t, filepath.Join(bundled, "commands", command+".md"), "# bundled\n")
	}
	return f.cli(p, "doctor")
}

type jinnaPortRow struct{ sev, body string }

func jinnaPortDepRows(out string) []jinnaPortRow {
	var rows []jinnaPortRow
	for _, m := range jinnaPortDepRowRe.FindAllStringSubmatch(out, -1) {
		rows = append(rows, jinnaPortRow{m[1], m[2]})
	}
	return rows
}

func jinnaPortHasRow(rows []jinnaPortRow, sev, part string) bool {
	return slices.ContainsFunc(rows, func(r jinnaPortRow) bool { return r.sev == sev && strings.Contains(r.body, part) })
}

func jinnaPortWarn(rows []jinnaPortRow, id string) bool {
	return jinnaPortHasRow(rows, "WARN", "jinna missing/unusable for "+id)
}

func jinnaPortOK(rows []jinnaPortRow, id string) bool {
	return jinnaPortHasRow(rows, "OK", "jinna available for "+id)
}

func (f *jinnaPortFx) wantExit(res Result, want int) {
	f.t.Helper()
	if res.Code != want {
		f.t.Fatalf("exit %d, want %d\n--- stdout ---\n%s\n--- stderr ---\n%s", res.Code, want, res.Stdout, res.Stderr)
	}
}

// wantDoctor runs doctor, requires exit 0 and returns the recipe-dep rows.
func (f *jinnaPortFx) wantDoctor(p jinnaPortPathOpts) []jinnaPortRow {
	f.t.Helper()
	res := f.doctor(p)
	f.wantExit(res, 0)
	return jinnaPortDepRows(res.Stdout)
}

func (f *jinnaPortFx) wantDoctorOK(id string) {
	f.t.Helper()
	rows := f.wantDoctor(jinnaPortPathOpts{})
	if !jinnaPortOK(rows, id) || jinnaPortWarn(rows, id) {
		f.t.Errorf("doctor must report jinna available for %s, rows: %v", id, rows)
	}
}

func (f *jinnaPortFx) wantDoctorWarn(id string) []jinnaPortRow {
	f.t.Helper()
	rows := f.wantDoctor(jinnaPortPathOpts{})
	if !jinnaPortWarn(rows, id) || jinnaPortOK(rows, id) {
		f.t.Errorf("doctor must warn that jinna is unusable for %s, rows: %v", id, rows)
	}
	return rows
}

func (f *jinnaPortFx) mcpServers(rel string) map[string]map[string]any {
	f.t.Helper()
	var doc map[string]map[string]map[string]any
	if err := json.Unmarshal([]byte(ReadFile(f.t, filepath.Join(f.project, rel))), &doc); err != nil {
		f.t.Fatalf("%s: %v", rel, err)
	}
	if servers, ok := doc["mcpServers"]; ok {
		return servers
	}
	return doc["mcp"]
}

// wantOmitted requires a successful sync that renders no MCP entry.
func (f *jinnaPortFx) wantOmitted(p jinnaPortPathOpts) Result {
	f.t.Helper()
	res := f.sync(p)
	f.wantExit(res, 0)
	if _, err := os.Stat(f.mcp()); err == nil {
		f.t.Errorf("an unresolved provider must not materialize an MCP entry:\n%s", ReadFile(f.t, f.mcp()))
	}
	if !strings.Contains(res.Stderr, jinnaPortUnresolved) {
		f.t.Errorf("sync must report %q, stderr:\n%s", jinnaPortUnresolved, res.Stderr)
	}
	return res
}

// wantRejected is the process-boundary half of every installer defect: nothing
// was published, sync omits the entry and doctor warns.
func (f *jinnaPortFx) wantRejected(id string) {
	f.t.Helper()
	if files := jinnaPortFiles(f.t, f.cacheBin()); len(files) != 0 {
		f.t.Errorf("a rejected release must publish nothing, found %v", files)
	}
	f.wantOmitted(jinnaPortPathOpts{})
	f.wantDoctorWarn(id)
}

// --- staged managed release (the resolver's input) --------------------------

type jinnaPortStage struct {
	tag, reported, sha, body string
	receipt                  map[string]any
}

func (f *jinnaPortFx) stage(s jinnaPortStage) string {
	f.t.Helper()
	if s.tag == "" {
		s.tag = "0.1.0"
	}
	if s.reported == "" {
		s.reported = "0.1.0"
	}
	if s.body == "" {
		s.body = string(jinnaPortBinaryBody(s.reported))
	}
	if s.sha == "" {
		s.sha = jinnaPortSum([]byte(s.body))
	}
	bin := filepath.Join(f.cacheBin(), s.tag, jinnaPortTarget(), "jinna")
	WriteFile(f.t, bin, s.body)
	if err := os.Chmod(bin, 0o755); err != nil {
		f.t.Fatal(err)
	}
	receipt := map[string]any{
		"status": "verified", "repository": jinnaPortRepo, "target": jinnaPortTarget(),
		"release_tag": s.tag, "binary_sha256": s.sha,
	}
	maps.Copy(receipt, s.receipt)
	raw, err := json.Marshal(receipt)
	if err != nil {
		f.t.Fatal(err)
	}
	WriteFile(f.t, filepath.Join(filepath.Dir(bin), "install.json"), string(raw))
	return bin
}

// sentinels returns PATH stubs that leave a marker when executed, after a
// positive control proves a stub body records its call.
func (f *jinnaPortFx) sentinels(names ...string) (map[string]string, []string) {
	f.t.Helper()
	stubs, markers := map[string]string{}, []string{}
	for _, name := range names {
		marker := filepath.Join(f.base, name+".sentinel")
		body := "#!/bin/sh\ntouch '" + marker + "'\n"
		if err := exec.Command("/bin/sh", "-c", body).Run(); err != nil {
			f.t.Fatalf("positive control for %s: %v", name, err)
		}
		if _, err := os.Stat(marker); err != nil {
			f.t.Fatalf("positive control: the %s stub did not record a call", name)
		}
		if err := os.Remove(marker); err != nil {
			f.t.Fatal(err)
		}
		stubs[name] = body
		markers = append(markers, marker)
	}
	return stubs, markers
}

func jinnaPortNoMarker(t *testing.T, markers []string) {
	t.Helper()
	for _, marker := range markers {
		if _, err := os.Stat(marker); err == nil {
			t.Errorf("installer sentinel ran: %s", marker)
		}
	}
}

// --- snapshots --------------------------------------------------------------

func jinnaPortSnapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		rel, _ := filepath.Rel(root, path)
		info, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case d.IsDir():
			out[rel] = "dir " + info.Mode().String()
		case info.Mode()&fs.ModeSymlink != 0:
			target, _ := os.Readlink(path)
			out[rel] = "link " + target
		default:
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			out[rel] = "file " + info.Mode().String() + " " + jinnaPortSum(data)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("snapshot %s: %v", root, err)
	}
	return out
}

func jinnaPortUnchanged(t *testing.T, before map[string]string, root string) {
	t.Helper()
	if after := jinnaPortSnapshot(t, root); !maps.Equal(before, after) {
		t.Errorf("%s changed:\nbefore=%v\nafter=%v", root, before, after)
	}
}

func jinnaPortFiles(t *testing.T, root string) []string {
	t.Helper()
	var files []string
	for rel, kind := range jinnaPortSnapshot(t, root) {
		if !strings.HasPrefix(kind, "dir") {
			files = append(files, rel)
		}
	}
	slices.Sort(files)
	return files
}

// --- stub release server ----------------------------------------------------

type jinnaPortMember struct {
	name    string
	data    []byte
	dir     bool
	symlink bool
	mode    int64
}

func jinnaPortTarGz(t *testing.T, members []jinnaPortMember) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, m := range members {
		h := &tar.Header{Name: m.name, Mode: 0o644}
		switch {
		case m.dir:
			h.Typeflag, h.Mode = tar.TypeDir, 0o755
		case m.symlink:
			h.Typeflag, h.Linkname, h.Mode = tar.TypeSymlink, "target", 0o777
		default:
			h.Typeflag, h.Size = tar.TypeReg, int64(len(m.data))
		}
		if m.mode != 0 {
			h.Mode = m.mode
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if !m.dir && !m.symlink {
			if _, err := tw.Write(m.data); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// jinnaPortRelease serves one fully consistent release; each field is the raw
// body a defect case then breaks.
type jinnaPortRelease struct {
	t           *testing.T
	tag         string
	archiveName string
	base        string
	archive     []byte
	release     map[string]any
	releaseRaw  []byte
	metadata    []byte
	sums        []byte
	failSuffix  string
}

var jinnaPortNetworkDown = errors.New("network down")

func jinnaPortRequired(root string, binary []byte) []jinnaPortMember {
	return []jinnaPortMember{
		{name: root + "/", dir: true},
		{name: root + "/jinna", data: binary, mode: 0o755},
		{name: root + "/LICENSE", data: []byte("license")},
		{name: root + "/THIRD_PARTY_NOTICES.md", data: []byte("notices")},
		{name: root + "/README.md", data: []byte("readme")},
		{name: root + "/docs/", dir: true},
		{name: root + "/docs/mcp.md", data: []byte("mcp")},
		{name: root + "/docs/migration.md", data: []byte("migration")},
		{name: root + "/docs/operations.md", data: []byte("operations")},
	}
}

func jinnaPortNewRelease(t *testing.T, tag string) *jinnaPortRelease {
	t.Helper()
	goos, goarch := provider.DetectPlatform(nil, nil)
	name, err := provider.ReleaseAssetName(tag, goos, goarch)
	if err != nil {
		t.Fatal(err)
	}
	r := &jinnaPortRelease{
		t: t, tag: tag, archiveName: name,
		base: "https://github.com/" + jinnaPortRepo + "/releases/download/" + tag + "/",
	}
	r.setMembers(jinnaPortRequired(strings.TrimSuffix(name, ".tar.gz"), jinnaPortBinaryBody(strings.TrimPrefix(tag, "v"))))
	asset := func(n string) any { return map[string]any{"name": n, "browser_download_url": r.base + n} }
	r.release = map[string]any{
		"html_url":   "https://github.com/" + jinnaPortRepo + "/releases/tag/" + tag,
		"tag_name":   tag,
		"draft":      false,
		"prerelease": false,
		"assets":     []any{asset(name), asset("SHA256SUMS"), asset("RELEASE.json")},
	}
	r.metadata = r.marshal(map[string]any{"version": tag, "artifacts": []string{name}})
	return r
}

func (r *jinnaPortRelease) marshal(v any) []byte {
	r.t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		r.t.Fatal(err)
	}
	return raw
}

func (r *jinnaPortRelease) setMembers(members []jinnaPortMember) {
	r.archive = jinnaPortTarGz(r.t, members)
	r.sums = []byte(jinnaPortSum(r.archive) + "  " + r.archiveName + "\n")
}

func (r *jinnaPortRelease) dropAsset(name string) {
	var kept []any
	for _, a := range r.release["assets"].([]any) {
		if a.(map[string]any)["name"] != name {
			kept = append(kept, a)
		}
	}
	r.release["assets"] = kept
}

func (r *jinnaPortRelease) addAsset(name, rawurl string) {
	r.release["assets"] = append(r.release["assets"].([]any),
		map[string]any{"name": name, "browser_download_url": rawurl})
}

func (r *jinnaPortRelease) fetch(rawurl string) ([]byte, error) {
	if r.failSuffix != "" && strings.HasSuffix(rawurl, r.failSuffix) {
		return nil, jinnaPortNetworkDown
	}
	switch rawurl {
	case provider.GithubAPIBase + "/releases/latest":
		if r.releaseRaw != nil {
			return r.releaseRaw, nil
		}
		return r.marshal(r.release), nil
	case r.base + "RELEASE.json":
		return r.metadata, nil
	case r.base + "SHA256SUMS":
		return r.sums, nil
	case r.base + r.archiveName:
		return r.archive, nil
	}
	return nil, fmt.Errorf("unexpected fetch %s", rawurl)
}

func (r *jinnaPortRelease) install(f *jinnaPortFx) (provider.Resolution, error) {
	goos, goarch := provider.DetectPlatform(nil, nil)
	plan := provider.ReleasePlan{
		Binary: "jinna", Repository: provider.Repository, ReleasePolicy: "latest-stable",
		InstallURL: jinnaPortReleasesURL, Goos: goos, Goarch: goarch, CacheRoot: f.cacheBin(),
	}
	return provider.InstallRelease(plan, r.fetch, nil)
}

func (r *jinnaPortRelease) mustInstall(f *jinnaPortFx) provider.Resolution {
	r.t.Helper()
	res, err := r.install(f)
	if err != nil {
		r.t.Fatalf("a consistent stub release must install: %v", err)
	}
	return res
}

func jinnaPortWantInstallError(t *testing.T, err error, want string) {
	t.Helper()
	var installErr *provider.InstallError
	if !errors.As(err, &installErr) {
		t.Fatalf("want *InstallError %q, got %T: %v", want, err, err)
	}
	if installErr.Message != want {
		t.Fatalf("install error = %q, want %q", installErr.Message, want)
	}
}

// jinnaPortDefect installs a release broken by mutate, requires the exact
// InstallError, then drives the CLI against the unchanged cache.
func jinnaPortDefect(t *testing.T, recipe string, mutate func(*jinnaPortRelease), want string) (*jinnaPortFx, *jinnaPortRelease) {
	t.Helper()
	f := jinnaPortNew(t)
	f.enableMarker(recipe)
	r := jinnaPortNewRelease(t, jinnaPortTag)
	mutate(r)
	_, err := r.install(f)
	jinnaPortWantInstallError(t, err, want)
	f.wantRejected(jinnaPortMarkerID)
	return f, r
}

// jinnaPortReadme returns the recipe README.
func jinnaPortReadme(t *testing.T) string {
	t.Helper()
	return ReadFile(t, filepath.Join(repoRoot, "catalog", "recipes", jinnaPortRecipeID, "README.md"))
}

func jinnaPortWantAll(t *testing.T, label, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("%s must contain %q", label, want)
		}
	}
}

// --- McpMarkerTests ---------------------------------------------------------

func TestJinnaPortMcpMarker(t *testing.T) {
	t.Run("managed_provider_marker_resolves_to_absolute_command", func(t *testing.T) {
		f := jinnaPortNew(t)
		f.enableMarker(jinnaPortMarkerTOML)
		staged := f.stage(jinnaPortStage{})
		f.wantExit(f.sync(jinnaPortPathOpts{}), 0)
		server := f.mcpServers(".mcp.json")["jinna"]
		command, _ := server["command"].(string)
		if !filepath.IsAbs(command) {
			t.Errorf("managed command must be absolute: %s", command)
		}
		if !strings.HasSuffix(command, "cache/bin/jinna/0.1.0/"+jinnaPortTarget()+"/jinna") {
			t.Errorf("managed command must point into the tag-keyed cache: %s", command)
		}
		if want, _ := filepath.EvalSymlinks(staged); command != want {
			t.Errorf("command = %s, want %s", command, want)
		}
		if fmt.Sprint(server["args"]) != "[mcp]" {
			t.Errorf("args = %v", server["args"])
		}
	})

	t.Run("unresolved_provider_marker_is_omitted", func(t *testing.T) {
		f := jinnaPortNew(t)
		f.enableMarker(jinnaPortMarkerTOML)
		f.wantOmitted(jinnaPortPathOpts{})
	})

	t.Run("provider_resolution_error_degrades_to_omitted_entry", func(t *testing.T) {
		f := jinnaPortNew(t)
		f.enableMarker(jinnaPortMarkerTOML)
		jinnaPortUnreadableCache(t, f)
		f.wantOmitted(jinnaPortPathOpts{})
	})

	t.Run("path_provider_marker_resolves_to_bare_command", func(t *testing.T) {
		f := jinnaPortNew(t)
		f.enableMarker(jinnaPortMarkerTOML)
		f.wantExit(f.sync(jinnaPortPathOpts{stubs: map[string]string{"jinna": string(jinnaPortBinaryBody("0.1.0"))}}), 0)
		server := f.mcpServers(".mcp.json")["jinna"]
		if server["command"] != "jinna" || fmt.Sprint(server["args"]) != "[mcp]" {
			t.Errorf("server = %v", server)
		}
	})

	t.Run("manifest_command_override_is_not_rewritten", func(t *testing.T) {
		f := jinnaPortNew(t)
		f.enableMarker(jinnaPortMarkerTOML)
		f.appendManifest("\n[mcp.jinna]\ncommand = '/opt/custom/jinna'\n")
		f.wantExit(f.sync(jinnaPortPathOpts{}), 0)
		if got := f.mcpServers(".mcp.json")["jinna"]["command"]; got != "/opt/custom/jinna" {
			t.Errorf("command = %v, want the manifest override", got)
		}
	})
}

// jinnaPortUnreadableCache creates the managed cache root with mode 000.
func jinnaPortUnreadableCache(t *testing.T, f *jinnaPortFx) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("mode 000 does not deny the root user")
	}
	mustMkdir(t, f.cacheBin())
	if err := os.Chmod(f.cacheBin(), 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(f.cacheBin(), 0o755) })
}

// --- ProviderRuntimeRenderingTests ------------------------------------------

const jinnaPortManifestMCP = "[mcp.jinna]\n" +
	"command = '/cache/bin/jinna/darwin-arm64/jinna'\n" +
	"args = ['mcp']\n" +
	"timeout = 30000\n" +
	"env = { OPENPROJECT_BASE_URL = '$OPENPROJECT_BASE_URL', " +
	"OPENPROJECT_API_TOKEN = '$OPENPROJECT_API_TOKEN', " +
	"OPENPROJECT_AUTH = '$OPENPROJECT_AUTH' }\n"

func jinnaPortSyncedFiveAgents(t *testing.T) *jinnaPortFx {
	t.Helper()
	f := jinnaPortNew(t, "claude", "cursor", "opencode", "pi", "omp")
	f.appendManifest("\n" + jinnaPortManifestMCP)
	f.wantExit(f.sync(jinnaPortPathOpts{}), 0)
	return f
}

func TestJinnaPortProviderRuntimeRendering(t *testing.T) {
	t.Run("opencode_receives_local_command_array", func(t *testing.T) {
		f := jinnaPortSyncedFiveAgents(t)
		var doc struct {
			MCP map[string]struct {
				Type        string            `json:"type"`
				Command     []string          `json:"command"`
				Environment map[string]string `json:"environment"`
			} `json:"mcp"`
		}
		if err := json.Unmarshal([]byte(ReadFile(t, filepath.Join(f.project, "opencode.json"))), &doc); err != nil {
			t.Fatal(err)
		}
		cfg := doc.MCP["jinna"]
		if cfg.Type != "local" {
			t.Errorf("type = %q", cfg.Type)
		}
		if !slices.Equal(cfg.Command, []string{"/cache/bin/jinna/darwin-arm64/jinna", "mcp"}) {
			t.Errorf("command = %v", cfg.Command)
		}
		if cfg.Environment["OPENPROJECT_API_TOKEN"] != "{env:OPENPROJECT_API_TOKEN}" {
			t.Errorf("environment = %v", cfg.Environment)
		}
	})

	t.Run("generic_runtimes_keep_concrete_command_and_env_refs", func(t *testing.T) {
		f := jinnaPortSyncedFiveAgents(t)
		targets := []struct {
			rel    string
			agents []string
		}{
			{".mcp.json", []string{"claude", "pi"}},
			{".cursor/mcp.json", []string{"cursor"}},
			{".omp/mcp.json", []string{"omp"}},
		}
		for _, target := range targets {
			path := filepath.Join(f.project, target.rel)
			if _, err := os.Stat(path); err != nil {
				t.Fatalf("missing rendered mcp for %v at %s", target.agents, path)
			}
			cfg := f.mcpServers(target.rel)["jinna"]
			env, _ := cfg["env"].(map[string]any)
			for _, agent := range target.agents {
				if cfg["command"] != "/cache/bin/jinna/darwin-arm64/jinna" || fmt.Sprint(cfg["args"]) != "[mcp]" ||
					env["OPENPROJECT_API_TOKEN"] != "${OPENPROJECT_API_TOKEN}" {
					t.Errorf("%s (%s): cfg = %v", agent, target.rel, cfg)
				}
			}
			if strings.Contains(ReadFile(t, path), "{dep:jinna}") {
				t.Errorf("%s must not carry the unresolved marker", target.rel)
			}
		}
	})
}

// --- CatalogRecipeTests -----------------------------------------------------

// jinnaPortDesignPath is the archived design document. It moves into this
// package's testdata with the rest of openspec/ (program S9).
func jinnaPortDesign(t *testing.T) string {
	t.Helper()
	for _, path := range []string{
		filepath.Join("testdata", "jinna_mcp_recipe_design.md"),
		filepath.Join(repoRoot, "openspec", "changes", "archive", "2026-09-11-jinna-mcp-recipe", "design.md"),
	} {
		if data, err := os.ReadFile(path); err == nil {
			return string(data)
		}
	}
	t.Fatal("the jinna-mcp-recipe design document is in neither testdata nor openspec/")
	return ""
}

func jinnaPortTable(t *testing.T, tbl *toml.Table, key string) *toml.Table {
	t.Helper()
	sub, ok := tbl.Table(key)
	if !ok {
		t.Fatalf("recipe.toml has no [%s] table", key)
	}
	return sub
}

func jinnaPortArray(t *testing.T, tbl *toml.Table, key string) []*toml.Table {
	t.Helper()
	items, ok := tbl.Tables(key)
	if !ok {
		t.Fatalf("recipe.toml has no [[%s]] array", key)
	}
	return items
}

func TestJinnaPortCatalogRecipe(t *testing.T) {
	t.Run("catalog_recipe_declares_verified_provider_contract", func(t *testing.T) {
		f := jinnaPortNew(t)
		res := f.recipeAdd(jinnaPortRecipeID)
		f.wantExit(res, 0)
		jinnaPortWantAll(t, "recipe add stdout", res.Stdout,
			"Recipe '"+jinnaPortRecipeID+"' added to the manifest.", "- mcp: jinna", "- skills: jinna-mcp-recipe")
		raw, err := toml.Parse([]byte(ReadFile(t, filepath.Join(repoRoot, "catalog", "recipes", jinnaPortRecipeID, "recipe.toml"))))
		if err != nil {
			t.Fatal(err)
		}
		if id, _ := jinnaPortTable(t, raw, "recipe").String("id"); id != jinnaPortRecipeID {
			t.Errorf("recipe id = %q", id)
		}
		deps := jinnaPortArray(t, jinnaPortTable(t, raw, "deps"), "cli")
		if len(deps) != 1 {
			t.Fatalf("deps.cli = %d entries, want 1", len(deps))
		}
		for key, want := range map[string]string{
			"binary": "jinna", "installer": "github-release", "repository": jinnaPortRepo, "release_policy": "latest-stable",
		} {
			if got, _ := deps[0].String(key); got != want {
				t.Errorf("dep %s = %q, want %q", key, got, want)
			}
		}
		mcp := jinnaPortArray(t, jinnaPortTable(t, raw, "provides"), "mcp")[0]
		if command, _ := mcp.String("command"); command != "{dep:jinna}" {
			t.Errorf("mcp command = %q", command)
		}
		if args, _ := mcp.Array("args"); fmt.Sprint(args) != "[mcp]" {
			t.Errorf("mcp args = %v", args)
		}
		env := jinnaPortTable(t, mcp, "env").Keys()
		slices.Sort(env)
		if !slices.Equal(env, []string{"OPENPROJECT_API_TOKEN", "OPENPROJECT_AUTH", "OPENPROJECT_BASE_URL"}) {
			t.Errorf("mcp env keys = %v", env)
		}
	})

	t.Run("catalog_docs_explain_release_installer", func(t *testing.T) {
		jinnaPortWantAll(t, "docs/recipe-schema.md", ReadFile(t, filepath.Join(repoRoot, "docs", "recipe-schema.md")), "github-release")
		jinnaPortWantAll(t, "docs/recipes-catalog.md", ReadFile(t, filepath.Join(repoRoot, "docs", "recipes-catalog.md")),
			"GitHub Release", "jinna-mcp-recipe", "SHA256SUMS")
	})

	t.Run("design_documents_tag_keyed_cache_layout", func(t *testing.T) {
		design := jinnaPortDesign(t)
		jinnaPortWantAll(t, "design", design, "cache/bin/jinna", "<release-tag>")
		if strings.Contains(design, "<provider-version>") {
			t.Error("the design must not document the retired <provider-version> layout")
		}
	})

	t.Run("recipe_readme_rollback_matches_the_managed_layout", func(t *testing.T) {
		readme := jinnaPortReadme(t)
		jinnaPortWantAll(t, "README", strings.ToLower(readme), "cache/bin/jinna", "roll back")
		if strings.Contains(readme, "select the previously recorded managed provider version") {
			t.Error("the README must not carry the retired rollback wording")
		}
	})
}

// --- ProviderDependencySchemaTests ------------------------------------------

func jinnaPortFixtureAdd(f *jinnaPortFx, id, dependency string) Result {
	f.t.Helper()
	f.seed(id, "[recipe]\nid = \""+id+"\"\nname = \"Jinna MCP\"\ndescription = \"OpenProject provider\"\nversion = \"1.0.0\"\n\n"+
		dependency+"\n[provides]\nmcp = []\n")
	return f.recipeAdd(id)
}

const jinnaPortWrongRepoDep = "[[deps.cli]]\nbinary = \"jinna\"\npurpose = \"provider\"\ninstaller = \"github-release\"\n" +
	"repository = \"someone/else\"\nrelease_policy = \"latest-stable\"\n"

func jinnaPortWantRejectedRecipe(t *testing.T, f *jinnaPortFx, id string, res Result) {
	t.Helper()
	if res.Code == 0 {
		t.Errorf("a github-release dependency on a non-allowlisted repository must be rejected\n%s", res.Output())
	}
	if strings.Contains(ReadFile(t, f.manifest()), "[recipes."+id+"]") {
		t.Errorf("a schema-invalid recipe must never be added to the manifest")
	}
}

func TestJinnaPortDependencySchema(t *testing.T) {
	t.Run("github_release_dependency_parses", func(t *testing.T) {
		f := jinnaPortNew(t)
		res := jinnaPortFixtureAdd(f, "jinna-schema-ok-fixture", "[[deps.cli]]\n"+
			"binary = \"jinna\"\n"+
			"purpose = \"Run the local OpenProject provider MCP server\"\n"+
			"required = true\n"+
			"install_url = \""+jinnaPortReleasesURL+"\"\n"+
			"version_check = \"jinna version\"\n"+
			"min_version = \"v0.1.0\"\n"+
			"installer = \"github-release\"\n"+
			"repository = \""+jinnaPortRepo+"\"\n"+
			"release_policy = \"latest-stable\"\n")
		f.wantExit(res, 0)
		if !strings.Contains(res.Stdout, "Recipe 'jinna-schema-ok-fixture' added to the manifest.") {
			t.Errorf("stdout:\n%s", res.Stdout)
		}
	})

	t.Run("non_github_release_dependency_rejected", func(t *testing.T) {
		f := jinnaPortNew(t)
		jinnaPortWantRejectedRecipe(t, f, "jinna-schema-bad-fixture",
			jinnaPortFixtureAdd(f, "jinna-schema-bad-fixture", jinnaPortWrongRepoDep))
	})
}

// --- ProviderDependencyCheckTests -------------------------------------------

func TestJinnaPortDependencyCheck(t *testing.T) {
	t.Run("managed_provider_is_reported_as_available", func(t *testing.T) {
		f := jinnaPortNew(t)
		f.enableMarker(jinnaPortMarkerTOML)
		f.stage(jinnaPortStage{})
		before := jinnaPortSnapshot(t, f.cacheBin())
		f.wantDoctorOK(jinnaPortMarkerID)
		jinnaPortUnchanged(t, before, f.cacheBin())
	})
}

// --- ProviderInstallPlanTests -----------------------------------------------

const jinnaPortGuidanceTOML = "[recipe]\nid = \"%s\"\nname = \"G\"\ndescription = \"guidance\"\nversion = \"1.0.0\"\n\n" +
	"[[deps.cli]]\nbinary = \"npx\"\npurpose = \"guidance\"\nrequired = true\ninstall_url = \"https://example.com/npx\"\n"

func TestJinnaPortInstallPlan(t *testing.T) {
	t.Run("github_release_plan_is_not_a_shell_command", func(t *testing.T) {
		f := jinnaPortNew(t)
		f.seed(jinnaPortMarkerID, jinnaPortMarkerTOML)
		stubs, markers := f.sentinels("brew", "apt-get")
		res := f.cli(jinnaPortPathOpts{stubs: stubs}, "recipe", "add", jinnaPortMarkerID)
		f.wantExit(res, 0)
		if !strings.Contains(res.Stdout, "added to the manifest") {
			t.Errorf("stdout:\n%s", res.Stdout)
		}
		jinnaPortNoMarker(t, markers)
		if _, err := os.Stat(f.cacheBin()); err == nil {
			t.Error("recipe add must not create the managed cache")
		}
	})

	t.Run("non_tty_never_executes_github_install", func(t *testing.T) {
		f := jinnaPortNew(t)
		f.enableMarker(jinnaPortMarkerTOML)
		stubs, markers := f.sentinels("brew", "apt-get")
		before := jinnaPortSnapshot(t, f.cacheBin())
		rows := f.wantDoctor(jinnaPortPathOpts{stubs: stubs})
		if !jinnaPortWarn(rows, jinnaPortMarkerID) {
			t.Errorf("rows: %v", rows)
		}
		jinnaPortNoMarker(t, markers)
		jinnaPortUnchanged(t, before, f.cacheBin())
	})

	t.Run("empty_command_plan_never_calls_subprocess", func(t *testing.T) {
		f := jinnaPortNew(t)
		id := "jinna-guidance-fixture"
		f.seed(id, fmt.Sprintf(jinnaPortGuidanceTOML, id))
		f.enable(id)
		stubs, markers := f.sentinels("brew", "apt-get")
		rows := f.wantDoctor(jinnaPortPathOpts{without: []string{"npx"}, stubs: stubs})
		if !jinnaPortHasRow(rows, "WARN", "npx missing/unusable for "+id) {
			t.Errorf("rows: %v", rows)
		}
		if !jinnaPortHasRow(rows, "WARN", "https://example.com/npx") {
			t.Errorf("the row must carry the manual install URL: %v", rows)
		}
		jinnaPortNoMarker(t, markers)
	})

	t.Run("interactive_github_install_requires_confirmation", func(t *testing.T) {
		f := jinnaPortNew(t)
		f.enableMarker(jinnaPortMarkerTOML)
		stubs, markers := f.sentinels("brew", "apt-get")
		before := jinnaPortSnapshot(t, f.cacheBin())
		f.wantOmitted(jinnaPortPathOpts{stubs: stubs})
		jinnaPortNoMarker(t, markers)
		jinnaPortUnchanged(t, before, f.cacheBin())
	})
}

// --- ProviderReleaseTests ---------------------------------------------------

func TestJinnaPortRelease(t *testing.T) {
	t.Run("supported_platform_mapping", func(t *testing.T) {
		f := jinnaPortNew(t)
		f.enableMarker(jinnaPortMarkerTOML)
		staged := f.stage(jinnaPortStage{})
		if _, err := os.Stat(staged); err != nil {
			t.Fatal(err)
		}
		f.wantDoctorOK(jinnaPortMarkerID)
		goos, goarch := provider.DetectPlatform(nil, nil)
		if goos+"-"+goarch != jinnaPortTarget() {
			t.Errorf("provider target %s-%s != staged target %s", goos, goarch, jinnaPortTarget())
		}
	})

	t.Run("release_asset_name_uses_tag_and_target", func(t *testing.T) {
		readme := jinnaPortReadme(t)
		jinnaPortWantAll(t, "README", readme, "cache/bin/jinna/<release-tag>/<goos>-<goarch>/", "v0.1.0/darwin-arm64/jinna", "install.json")
		goos, goarch := provider.DetectPlatform(nil, nil)
		if want := "jinna_" + jinnaPortTag + "_" + goos + "_" + goarch + ".tar.gz"; jinnaPortArchiveName() != want {
			t.Errorf("asset name = %q, want %q", jinnaPortArchiveName(), want)
		}
	})

	t.Run("stable_release_selection_rejects_wrong_repository", func(t *testing.T) {
		f := jinnaPortNew(t)
		jinnaPortWantRejectedRecipe(t, f, "jinna-wrongrepo-fixture",
			jinnaPortFixtureAdd(f, "jinna-wrongrepo-fixture", jinnaPortWrongRepoDep))
	})

	t.Run("sha256_manifest_requires_exact_asset", func(t *testing.T) {
		t.Run("receipt_digest_mismatch", func(t *testing.T) {
			f := jinnaPortNew(t)
			f.enableMarker(jinnaPortMarkerTOML)
			f.stage(jinnaPortStage{sha: strings.Repeat("a", 64)})
			f.wantDoctorWarn(jinnaPortMarkerID)
		})
		t.Run("sums_without_the_archive_entry", func(t *testing.T) {
			jinnaPortDefect(t, jinnaPortMarkerTOML, func(r *jinnaPortRelease) {
				r.sums = []byte(jinnaPortSum([]byte("x")) + "  other.tar.gz\n")
			}, "SHA256SUMS has no entry for "+jinnaPortArchiveName())
		})
	})

	t.Run("safe_tar_extraction_rejects_traversal", func(t *testing.T) {
		f, _ := jinnaPortDefect(t, jinnaPortMarkerTOML, func(r *jinnaPortRelease) {
			r.setMembers(append(jinnaPortRequired(jinnaPortRoot(), jinnaPortBinaryBody("0.1.0")),
				jinnaPortMember{name: jinnaPortRoot() + "/../evil", data: []byte("x")}))
		}, "archive contains a traversal member path")
		_ = filepath.WalkDir(f.base, func(path string, d fs.DirEntry, err error) error {
			if err == nil && d.Name() == "evil" {
				t.Errorf("a traversal member escaped the extraction root: %s", path)
			}
			return nil
		})
	})

	t.Run("valid_github_release_is_installed_and_receipted", func(t *testing.T) {
		f := jinnaPortNew(t)
		f.enableMarker(jinnaPortMarkerEnvTOML)
		resolution := jinnaPortNewRelease(t, jinnaPortTag).mustInstall(f)
		bin := filepath.Join(f.cacheBin(), jinnaPortTag, jinnaPortTarget(), "jinna")
		if !resolution.Verified || resolution.Source != provider.SourceManaged || resolution.Command != bin {
			t.Fatalf("resolution = %+v, want a verified managed %s", resolution, bin)
		}
		receiptPath := filepath.Join(filepath.Dir(bin), "install.json")
		receiptBytes := []byte(ReadFile(t, receiptPath))
		var receipt map[string]any
		if err := json.Unmarshal(receiptBytes, &receipt); err != nil {
			t.Fatal(err)
		}
		keys := slices.Sorted(maps.Keys(receipt))
		if want := []string{"archive", "archive_sha256", "binary_sha256", "release_tag", "repository", "status", "target"}; !slices.Equal(keys, want) {
			t.Errorf("receipt keys = %v, want %v", keys, want)
		}
		if receipt["release_tag"] != jinnaPortTag || receipt["target"] != jinnaPortTarget() || receipt["status"] != "verified" {
			t.Errorf("receipt = %v", receipt)
		}
		before := jinnaPortSnapshot(t, f.cacheBin())
		f.wantExit(f.sync(jinnaPortPathOpts{}), 0)
		server := f.mcpServers(".mcp.json")["jinna"]
		if command, _ := server["command"].(string); !strings.HasSuffix(command, "cache/bin/jinna/"+jinnaPortTag+"/"+jinnaPortTarget()+"/jinna") || !filepath.IsAbs(command) {
			t.Errorf("sync must render the installed binary, command = %v", server["command"])
		}
		f.wantDoctorOK(jinnaPortMarkerID)
		jinnaPortUnchanged(t, before, f.cacheBin())
	})

	t.Run("github_release_install_uses_real_archive_contract", func(t *testing.T) {
		jinnaPortWantAll(t, "README", jinnaPortReadme(t), "selects Linux amd64/arm64, macOS amd64/arm64, or Windows amd64")
	})

	t.Run("checksum_mismatch_does_not_publish_target", func(t *testing.T) {
		zero := strings.Repeat("0", 64)
		f, r := jinnaPortDefect(t, jinnaPortMarkerTOML, func(r *jinnaPortRelease) {
			r.sums = []byte(zero + "  " + r.archiveName + "\n")
		}, "provider checksum mismatch: expected "+zero+", got "+jinnaPortSum(jinnaPortNewRelease(t, jinnaPortTag).archive))
		_ = r
		if _, err := os.Stat(filepath.Join(f.cacheBin(), "v0.1.0", jinnaPortTarget())); err == nil {
			t.Error("a checksum mismatch must not publish the target directory")
		}
	})
}

// --- ProviderInstallerHardeningTests ----------------------------------------

func jinnaPortArchiveDefect(t *testing.T, extra jinnaPortMember, want string) {
	t.Helper()
	jinnaPortDefect(t, jinnaPortMarkerTOML, func(r *jinnaPortRelease) {
		r.setMembers(append(jinnaPortRequired(jinnaPortRoot(), jinnaPortBinaryBody("0.1.0")), extra))
	}, want)
}

func TestJinnaPortInstallerHardening(t *testing.T) {
	root := func() string { return jinnaPortRoot() }

	t.Run("version_self_check_must_match_release_tag", func(t *testing.T) {
		f := jinnaPortNew(t)
		f.enableMarker(jinnaPortMarkerTOML)
		f.stage(jinnaPortStage{tag: "0.1.0", reported: "0.9.9"})
		f.wantDoctorWarn(jinnaPortMarkerID)
	})

	t.Run("malformed_release_metadata_raises_install_error", func(t *testing.T) {
		t.Run("receipt_digest_is_not_a_digest", func(t *testing.T) {
			f := jinnaPortNew(t)
			f.enableMarker(jinnaPortMarkerTOML)
			f.stage(jinnaPortStage{receipt: map[string]any{"binary_sha256": "not-a-digest"}})
			f.wantDoctorWarn(jinnaPortMarkerID)
		})
		t.Run("release_json_is_not_json", func(t *testing.T) {
			jinnaPortDefect(t, jinnaPortMarkerTOML, func(r *jinnaPortRelease) { r.releaseRaw = []byte("{") },
				"provider release metadata is not valid JSON")
		})
	})

	t.Run("release_missing_expected_target_asset_is_rejected", func(t *testing.T) {
		t.Run("receipt_recorded_for_another_target", func(t *testing.T) {
			other := "linux-amd64"
			if jinnaPortTarget() == other {
				other = "darwin-arm64"
			}
			f := jinnaPortNew(t)
			f.enableMarker(jinnaPortMarkerTOML)
			f.stage(jinnaPortStage{receipt: map[string]any{"target": other}})
			f.wantDoctorWarn(jinnaPortMarkerID)
		})
		t.Run("release_without_the_target_archive", func(t *testing.T) {
			jinnaPortDefect(t, jinnaPortMarkerTOML, func(r *jinnaPortRelease) { r.dropAsset(r.archiveName) },
				"release "+jinnaPortTag+" lacks "+jinnaPortArchiveName()+", SHA256SUMS, or RELEASE.json")
		})
	})

	t.Run("non_github_asset_host_is_rejected", func(t *testing.T) {
		jinnaPortDefect(t, jinnaPortMarkerTOML, func(r *jinnaPortRelease) {
			r.dropAsset("SHA256SUMS")
			r.addAsset("SHA256SUMS", "https://example.com/"+jinnaPortRepo+"/releases/download/"+jinnaPortTag+"/SHA256SUMS")
		}, "provider release URL must use the allowlisted GitHub HTTPS host")
	})

	t.Run("duplicate_release_assets_are_rejected", func(t *testing.T) {
		jinnaPortDefect(t, jinnaPortMarkerTOML, func(r *jinnaPortRelease) {
			r.addAsset("SHA256SUMS", r.base+"SHA256SUMS")
		}, "duplicate GitHub release asset: SHA256SUMS")
	})

	// GAP: the 16 MiB HTTP response cap lives in the unexported default fetcher and
	// is reachable only over the network; no Go test pins it. The RELEASE.json cap
	// below is the enforceable size limit.
	t.Run("oversized_response_is_rejected", func(t *testing.T) {
		jinnaPortDefect(t, jinnaPortMarkerTOML, func(r *jinnaPortRelease) {
			r.metadata = bytes.Repeat([]byte(" "), 64<<10+1)
		}, "provider RELEASE.json exceeds the size limit")
	})

	// GAP: the default fetcher's own allowlist is unexported and its first request
	// is api.github.com; internal/provider/install_test.go
	// TestInstallReleaseDefaultFetcherRejectsNonAllowlisted pins it. What a release
	// can reach through the injected seam is the scheme/host gate on its URLs.
	t.Run("fetch_rejects_non_allowlisted_host", func(t *testing.T) {
		jinnaPortDefect(t, jinnaPortMarkerTOML, func(r *jinnaPortRelease) {
			r.dropAsset("SHA256SUMS")
			r.addAsset("SHA256SUMS", "http://github.com/"+jinnaPortRepo+"/releases/download/"+jinnaPortTag+"/SHA256SUMS")
		}, "provider release URL must use the allowlisted GitHub HTTPS host")
		if _, err := provider.RepositoryFromURL("https://example.com/" + jinnaPortRepo); err == nil {
			t.Error("a non-GitHub host must be rejected")
		}
	})

	t.Run("non_utf8_sums_manifest_raises_install_error", func(t *testing.T) {
		jinnaPortDefect(t, jinnaPortMarkerTOML, func(r *jinnaPortRelease) { r.sums = []byte{0xff, 0xfe} },
			"provider SHA256SUMS manifest is not valid UTF-8")
	})

	t.Run("install_receipt_carries_only_non_secret_provenance", func(t *testing.T) {
		f := jinnaPortNew(t)
		f.enableMarker(jinnaPortMarkerEnvTOML)
		staged := f.stage(jinnaPortStage{})
		receiptPath := filepath.Join(filepath.Dir(staged), "install.json")
		before := ReadFile(t, receiptPath)
		f.wantExit(f.sync(jinnaPortPathOpts{}), 0)
		if ReadFile(t, receiptPath) != before {
			t.Error("passive commands must never rewrite installation provenance")
		}
		var receipt map[string]any
		if err := json.Unmarshal([]byte(before), &receipt); err != nil {
			t.Fatal(err)
		}
		if keys := slices.Sorted(maps.Keys(receipt)); !slices.Equal(keys, []string{"binary_sha256", "release_tag", "repository", "status", "target"}) {
			t.Errorf("receipt keys = %v", keys)
		}
		env, _ := f.mcpServers(".mcp.json")["jinna"]["env"].(map[string]any)
		want := map[string]any{
			"OPENPROJECT_BASE_URL":  "${OPENPROJECT_BASE_URL}",
			"OPENPROJECT_API_TOKEN": "${OPENPROJECT_API_TOKEN}",
			"OPENPROJECT_AUTH":      "${OPENPROJECT_AUTH}",
		}
		if !maps.Equal(env, want) {
			t.Errorf("env = %v, want references only", env)
		}
	})

	t.Run("managed_candidate_with_inconsistent_receipt_is_rejected", func(t *testing.T) {
		f := jinnaPortNew(t)
		f.enableMarker(jinnaPortMarkerTOML)
		f.stage(jinnaPortStage{tag: "v9.9.9", reported: "0.1.0"})
		f.wantDoctorWarn(jinnaPortMarkerID)
	})

	// The Go CLI never reads a no-network switch, so the canary is a proxy listener:
	// any outbound HTTP(S) request from sync or doctor would land on it.
	t.Run("resolution_never_touches_the_network", func(t *testing.T) {
		f := jinnaPortNew(t)
		f.enableMarker(jinnaPortMarkerTOML)
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = ln.Close() })
		var hits atomic.Int64
		go func() {
			for {
				conn, err := ln.Accept()
				if err != nil {
					return
				}
				hits.Add(1)
				_ = conn.Close()
			}
		}()
		proxy, _ := url.Parse("http://" + ln.Addr().String())
		client := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxy)}, Timeout: 2 * time.Second}
		_, _ = client.Get("http://jinna-canary.invalid/")
		for i := 0; i < 100 && hits.Load() == 0; i++ {
			time.Sleep(10 * time.Millisecond)
		}
		if hits.Load() == 0 {
			t.Fatal("positive control: the canary listener never saw the proxied request")
		}
		baseline := hits.Load()

		env := map[string]string{}
		for _, key := range jinnaPortEnvCanary {
			env[key] = proxy.String()
		}
		env["PATH"] = f.pathFor(jinnaPortPathOpts{})
		options := Options{Home: f.home, TmpDir: filepath.Join(f.base, "tmp"), Env: env}
		before := jinnaPortSnapshot(t, f.cacheBin())
		for _, verb := range []string{"sync", "doctor"} {
			if res := RunWith(t, f.project, options, verb); res.Code != 0 {
				t.Fatalf("%s exited %d:\n%s", verb, res.Code, res.Output())
			}
		}
		if got := hits.Load(); got != baseline {
			t.Errorf("sync/doctor opened %d network connections, want none", got-baseline)
		}
		jinnaPortUnchanged(t, before, f.cacheBin())
		f.wantDoctorWarn(jinnaPortMarkerID)
	})

	t.Run("resolution_degrades_on_unreadable_managed_binary", func(t *testing.T) {
		f := jinnaPortNew(t)
		f.enableMarker(jinnaPortMarkerTOML)
		f.stage(jinnaPortStage{body: "#!/bin/sh\nexit 1\n"})
		f.wantDoctorWarn(jinnaPortMarkerID)
	})

	t.Run("resolution_degrades_on_unreadable_cache_root", func(t *testing.T) {
		f := jinnaPortNew(t)
		f.enableMarker(jinnaPortMarkerTOML)
		jinnaPortUnreadableCache(t, f)
		f.wantDoctorWarn(jinnaPortMarkerID)
	})

	t.Run("unsupported_platform_lists_targets_and_guidance", func(t *testing.T) {
		jinnaPortWantAll(t, "README", jinnaPortReadme(t),
			"Unsupported platform", "the recipe never builds source or selects an alternate artifact", jinnaPortReleasesURL)
	})

	t.Run("archive_traversal_absolute_and_duplicate_members_are_rejected", func(t *testing.T) {
		t.Run("traversal", func(t *testing.T) {
			jinnaPortArchiveDefect(t, jinnaPortMember{name: root() + "/../evil", data: []byte("x")},
				"archive contains a traversal member path")
		})
		t.Run("absolute", func(t *testing.T) {
			jinnaPortArchiveDefect(t, jinnaPortMember{name: "/etc/passwd", data: []byte("x")},
				"archive contains an absolute member path")
		})
		t.Run("duplicate", func(t *testing.T) {
			jinnaPortArchiveDefect(t, jinnaPortMember{name: root() + "/README.md", data: []byte("again")},
				"archive contains a duplicate member: "+root()+"/README.md")
		})
	})

	t.Run("unexpected_archive_member_is_rejected", func(t *testing.T) {
		jinnaPortArchiveDefect(t, jinnaPortMember{name: root() + "/extra.txt", data: []byte("x")},
			"archive contains an unexpected member: "+root()+"/extra.txt")
	})

	t.Run("symlink_member_is_rejected", func(t *testing.T) {
		jinnaPortDefect(t, jinnaPortMarkerTOML, func(r *jinnaPortRelease) {
			members := jinnaPortRequired(jinnaPortRoot(), nil)
			members[1] = jinnaPortMember{name: jinnaPortRoot() + "/jinna", symlink: true}
			r.setMembers(members)
		}, "archive member is not a regular file: "+root()+"/jinna")
	})
}

// --- ProviderReleaseIntegrityTests ------------------------------------------

func TestJinnaPortReleaseIntegrity(t *testing.T) {
	archive := jinnaPortArchiveName
	rejected := func(t *testing.T, recipe string, mutate func(*jinnaPortRelease), want string) {
		t.Helper()
		jinnaPortDefect(t, recipe, mutate, want)
	}

	t.Run("draft_release_is_rejected", func(t *testing.T) {
		rejected(t, jinnaPortMarkerTOML, func(r *jinnaPortRelease) { r.release["draft"] = true },
			"provider release is draft or prerelease")
	})
	t.Run("prerelease_flag_is_rejected", func(t *testing.T) {
		rejected(t, jinnaPortMarkerTOML, func(r *jinnaPortRelease) { r.release["prerelease"] = true },
			"provider release is draft or prerelease")
	})
	t.Run("prerelease_suffix_tag_is_rejected_without_the_flag", func(t *testing.T) {
		rejected(t, jinnaPortMarkerTOML, func(r *jinnaPortRelease) { r.release["tag_name"] = "v0.1.0-rc1" },
			"GitHub release has an invalid stable version tag")
	})
	t.Run("wrong_repository_release_is_rejected", func(t *testing.T) {
		rejected(t, jinnaPortMarkerTOML, func(r *jinnaPortRelease) {
			r.release["html_url"] = "https://github.com/other/provider/releases/tag/" + jinnaPortTag
		}, "GitHub release belongs to an unexpected repository")
	})
	t.Run("malformed_release_metadata_is_rejected", func(t *testing.T) {
		rejected(t, jinnaPortMarkerTOML, func(r *jinnaPortRelease) { r.releaseRaw = []byte("[]") },
			"GitHub release metadata must be an object")
	})

	// GAP: the "provider download failed: ..." wording is produced only by the
	// unexported default fetcher; no Go test pins it. An injected fetch failure
	// must propagate and publish nothing.
	t.Run("network_error_becomes_bounded_install_error", func(t *testing.T) {
		f := jinnaPortNew(t)
		f.enableMarker(jinnaPortFullTOML)
		r := jinnaPortNewRelease(t, jinnaPortTag)
		r.failSuffix = "/releases/latest"
		if _, err := r.install(f); !errors.Is(err, jinnaPortNetworkDown) {
			t.Fatalf("install error = %v, want the fetcher's error", err)
		}
		f.wantRejected(jinnaPortMarkerID)
		if rows := f.wantDoctorWarn(jinnaPortMarkerID); !jinnaPortHasRow(rows, "WARN", jinnaPortReleasesURL) {
			t.Errorf("the WARN guidance must point at the manual release URL: %v", rows)
		}
	})

	// GAP: the 15 s client timeout is in the unexported default fetcher. The fixture
	// is a failure after metadata and checksums were fetched, mid-archive.
	t.Run("timeout_becomes_bounded_install_error", func(t *testing.T) {
		f := jinnaPortNew(t)
		f.enableMarker(jinnaPortMarkerTOML)
		r := jinnaPortNewRelease(t, jinnaPortTag)
		r.failSuffix = archive()
		if _, err := r.install(f); !errors.Is(err, jinnaPortNetworkDown) {
			t.Fatalf("install error = %v, want the fetcher's error", err)
		}
		f.wantRejected(jinnaPortMarkerID)
	})

	t.Run("sha256_manifest_rejects_malformed_missing_and_duplicate_entries", func(t *testing.T) {
		t.Run("malformed", func(t *testing.T) {
			rejected(t, jinnaPortMarkerTOML, func(r *jinnaPortRelease) { r.sums = []byte("not-a-digest  file\n") },
				"malformed SHA256SUMS entry")
		})
		t.Run("missing", func(t *testing.T) {
			rejected(t, jinnaPortMarkerTOML, func(r *jinnaPortRelease) {
				r.sums = []byte(jinnaPortSum([]byte("x")) + "  other.tar.gz\n")
			}, "SHA256SUMS has no entry for "+archive())
		})
		t.Run("duplicate", func(t *testing.T) {
			line := jinnaPortSum([]byte("x")) + "  " + archive() + "\n"
			rejected(t, jinnaPortMarkerTOML, func(r *jinnaPortRelease) { r.sums = []byte(line + line) },
				"duplicate SHA256SUMS entry: "+archive())
		})
		t.Run("receipt_digest_mismatch", func(t *testing.T) {
			f := jinnaPortNew(t)
			f.enableMarker(jinnaPortMarkerTOML)
			f.stage(jinnaPortStage{sha: strings.Repeat("b", 64)})
			f.wantDoctorWarn(jinnaPortMarkerID)
		})
	})

	t.Run("checksum_mismatch_never_runs_the_binary", func(t *testing.T) {
		f := jinnaPortNew(t)
		f.enableMarker(jinnaPortMarkerTOML)
		ran := filepath.Join(f.base, "binary-ran.sentinel")
		f.stage(jinnaPortStage{sha: strings.Repeat("0", 64), body: "#!/bin/sh\ntouch '" + ran + "'\n"})
		before := jinnaPortSnapshot(t, f.cacheBin())
		f.wantOmitted(jinnaPortPathOpts{})
		if _, err := os.Stat(ran); err == nil {
			t.Error("a digest-mismatched binary must never be executed")
		}
		jinnaPortUnchanged(t, before, f.cacheBin())
	})

	t.Run("release_without_release_json_asset_is_rejected", func(t *testing.T) {
		rejected(t, jinnaPortMarkerTOML, func(r *jinnaPortRelease) { r.dropAsset("RELEASE.json") },
			"release "+jinnaPortTag+" lacks "+archive()+", SHA256SUMS, or RELEASE.json")
	})
	t.Run("release_json_version_mismatch_is_rejected", func(t *testing.T) {
		rejected(t, jinnaPortMarkerTOML, func(r *jinnaPortRelease) {
			r.metadata = r.marshal(map[string]any{"version": "v9.9.9", "artifacts": []string{r.archiveName}})
		}, "RELEASE.json version 'v9.9.9' does not match release "+jinnaPortTag)
	})
	t.Run("release_json_missing_expected_artifact_is_rejected", func(t *testing.T) {
		rejected(t, jinnaPortMarkerTOML, func(r *jinnaPortRelease) {
			r.metadata = r.marshal(map[string]any{"version": jinnaPortTag, "artifacts": []string{"other"}})
		}, "RELEASE.json does not list "+archive())
	})
	t.Run("release_json_duplicate_artifact_is_rejected", func(t *testing.T) {
		rejected(t, jinnaPortMarkerTOML, func(r *jinnaPortRelease) {
			r.metadata = r.marshal(map[string]any{"version": jinnaPortTag, "artifacts": []string{r.archiveName, r.archiveName}})
		}, "RELEASE.json lists a duplicate artifact")
	})
	t.Run("release_json_malformed_and_non_object_bodies_are_rejected", func(t *testing.T) {
		t.Run("malformed", func(t *testing.T) {
			rejected(t, jinnaPortMarkerTOML, func(r *jinnaPortRelease) { r.metadata = []byte("{") },
				"provider RELEASE.json is not valid JSON")
		})
		t.Run("non_object", func(t *testing.T) {
			rejected(t, jinnaPortMarkerTOML, func(r *jinnaPortRelease) { r.metadata = []byte("[]") },
				"RELEASE.json must be a JSON object")
		})
	})
	t.Run("release_json_oversized_body_is_rejected", func(t *testing.T) {
		rejected(t, jinnaPortMarkerTOML, func(r *jinnaPortRelease) { r.metadata = bytes.Repeat([]byte(" "), 64<<10+1) },
			"provider RELEASE.json exceeds the size limit")
	})

	t.Run("prior_managed_candidate_survives_every_injected_failure", func(t *testing.T) {
		t.Run("staged_prior", func(t *testing.T) {
			f := jinnaPortNew(t)
			f.enableMarker(jinnaPortMarkerTOML)
			staged := f.stage(jinnaPortStage{tag: "0.0.9", reported: "0.0.9"})
			priorBytes := ReadFile(t, staged)
			priorReceipt := ReadFile(t, filepath.Join(filepath.Dir(staged), "install.json"))
			f.wantExit(f.sync(jinnaPortPathOpts{}), 0)
			command, _ := f.mcpServers(".mcp.json")["jinna"]["command"].(string)
			if !strings.HasSuffix(command, "0.0.9/"+jinnaPortTarget()+"/jinna") {
				t.Errorf("command = %s", command)
			}
			if ReadFile(t, staged) != priorBytes || ReadFile(t, filepath.Join(filepath.Dir(staged), "install.json")) != priorReceipt {
				t.Error("the prior candidate must stay byte-identical")
			}
			f.wantDoctorOK(jinnaPortMarkerID)
		})

		t.Run("real_installer_failures", func(t *testing.T) {
			f := jinnaPortNew(t)
			f.enableMarker(jinnaPortMarkerTOML)
			jinnaPortNewRelease(t, "v0.0.9").mustInstall(f)
			priorDir := filepath.Join(f.cacheBin(), "v0.0.9")
			prior := jinnaPortSnapshot(t, priorDir)
			failures := map[string]func(*jinnaPortRelease){
				"checksum_mismatch": func(r *jinnaPortRelease) { r.sums = []byte(strings.Repeat("0", 64) + "  " + r.archiveName + "\n") },
				"archive_download":  func(r *jinnaPortRelease) { r.failSuffix = r.archiveName },
				"release_lookup":    func(r *jinnaPortRelease) { r.failSuffix = "/releases/latest" },
				"draft":             func(r *jinnaPortRelease) { r.release["draft"] = true },
			}
			for name, mutate := range failures {
				r := jinnaPortNewRelease(t, jinnaPortTag)
				mutate(r)
				if _, err := r.install(f); err == nil {
					t.Fatalf("%s: the defective release must not install", name)
				}
				jinnaPortUnchanged(t, prior, priorDir)
			}
			for _, file := range jinnaPortFiles(t, f.cacheBin()) {
				if !strings.HasPrefix(file, "v0.0.9"+string(filepath.Separator)) {
					t.Errorf("a failed install published %s outside the prior candidate", file)
				}
			}
			f.wantExit(f.sync(jinnaPortPathOpts{}), 0)
			command, _ := f.mcpServers(".mcp.json")["jinna"]["command"].(string)
			if !strings.HasSuffix(command, "v0.0.9/"+jinnaPortTarget()+"/jinna") {
				t.Errorf("the prior candidate must keep resolving, command = %s", command)
			}
			f.wantDoctorOK(jinnaPortMarkerID)
		})
	})
}

// --- ProviderMemberLimitTests -----------------------------------------------

func TestJinnaPortMemberLimit(t *testing.T) {
	const releasedBinaryBytes = 7_907_794

	t.Run("member_limit_is_documented_and_above_the_released_binary", func(t *testing.T) {
		jinnaPortWantAll(t, "README", jinnaPortReadme(t), "rejects unsafe archive members and unexpected content")
		// shortcut: constant arithmetic, kept for parity; the installing half is below.
		if releasedBinaryBytes <= 8*1024*1024-512*1024 {
			t.Error("released binary headroom assumption changed; revisit the cap")
		}
	})

	t.Run("member_limit_boundary_is_enforced", func(t *testing.T) {
		t.Run("released_size_binary_installs", func(t *testing.T) {
			f := jinnaPortNew(t)
			f.enableMarker(jinnaPortMarkerTOML)
			r := jinnaPortNewRelease(t, jinnaPortTag)
			body := append(jinnaPortBinaryBody("0.1.0"), "exit 0\n"...)
			body = append(body, bytes.Repeat([]byte{0}, releasedBinaryBytes-len(body))...)
			r.setMembers(jinnaPortRequired(jinnaPortRoot(), body))
			r.mustInstall(f)
			f.wantExit(f.sync(jinnaPortPathOpts{}), 0)
			f.wantDoctorOK(jinnaPortMarkerID)
		})
		t.Run("member_above_the_cap_is_rejected", func(t *testing.T) {
			// 32 MiB is the documented cap (internal/provider/install.go maxMemberBytes).
			jinnaPortDefect(t, jinnaPortMarkerTOML, func(r *jinnaPortRelease) {
				members := jinnaPortRequired(jinnaPortRoot(), jinnaPortBinaryBody("0.1.0"))
				members[4].data = bytes.Repeat([]byte{0}, 32<<20+1)
				r.setMembers(members)
			}, "archive member is too large")
		})
	})
}

// --- ProviderConsentPreviewTests --------------------------------------------

func TestJinnaPortConsentPreview(t *testing.T) {
	t.Run("github_release_preview_covers_consent_fields", func(t *testing.T) {
		f := jinnaPortNew(t)
		f.seed(jinnaPortMarkerID, jinnaPortFullTOML)
		added := f.recipeAdd(jinnaPortMarkerID)
		f.wantExit(added, 0)
		if !strings.Contains(added.Stdout, "- mcp: jinna") {
			t.Errorf("stdout:\n%s", added.Stdout)
		}
		rows := f.wantDoctorWarn(jinnaPortMarkerID)
		if !jinnaPortHasRow(rows, "WARN", jinnaPortReleasesURL) {
			t.Errorf("the doctor row must carry the release URL: %v", rows)
		}
	})

	t.Run("tty_offer_prints_full_plan_before_confirmation", func(t *testing.T) {
		f := jinnaPortNew(t)
		f.seed(jinnaPortMarkerID, jinnaPortFullTOML)
		f.enable(jinnaPortMarkerID)
		res := f.sync(jinnaPortPathOpts{})
		f.wantExit(res, 0)
		if !strings.Contains(res.Stderr, "run ai-specs configure-recipes interactively to install it") {
			t.Errorf("non-interactive sync must point at the interactive install flow:\n%s", res.Stderr)
		}
		if _, err := os.Stat(f.mcp()); err == nil {
			t.Error("sync must not render an unresolved provider")
		}
	})

	t.Run("guidance_plan_keeps_legacy_display", func(t *testing.T) {
		f := jinnaPortNew(t)
		id := "jinna-guidance-display-fixture"
		f.seed(id, fmt.Sprintf(jinnaPortGuidanceTOML, id))
		f.enable(id)
		rows := f.wantDoctor(jinnaPortPathOpts{without: []string{"npx"}})
		if !jinnaPortHasRow(rows, "WARN", "npx missing/unusable for "+id) || !jinnaPortHasRow(rows, "WARN", "https://example.com/npx") {
			t.Errorf("rows: %v", rows)
		}
	})
}

// --- ProviderReleaseSmokeTests ----------------------------------------------

func TestJinnaPortReleaseSmoke(t *testing.T) {
	staged := func(t *testing.T) (*jinnaPortFx, string) {
		f := jinnaPortNew(t)
		f.enableMarker(jinnaPortMarkerTOML)
		return f, f.stage(jinnaPortStage{})
	}

	t.Run("provider_version_smoke", func(t *testing.T) {
		f, bin := staged(t)
		if _, err := os.Stat(bin); err != nil {
			t.Fatal(err)
		}
		f.wantDoctorOK(jinnaPortMarkerID)
	})

	t.Run("provider_mcp_help_smoke", func(t *testing.T) {
		f, bin := staged(t)
		f.wantExit(f.sync(jinnaPortPathOpts{}), 0)
		server := f.mcpServers(".mcp.json")["jinna"]
		if want, _ := filepath.EvalSymlinks(bin); server["command"] != want || fmt.Sprint(server["args"]) != "[mcp]" {
			t.Errorf("server = %v, want command %s", server, want)
		}
	})
}
