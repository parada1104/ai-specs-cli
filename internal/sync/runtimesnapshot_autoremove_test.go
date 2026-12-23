package sync

import (
	"os"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/projectcache"
)

func TestRuntimeSnapshotRecordsAutoRemoveMerged(t *testing.T) {
	for _, tc := range []struct {
		name string
		cfg  map[string]any
		want string
	}{
		{"default", map[string]any{}, "auto_remove_merged = true\n"},
		{"bool", map[string]any{"auto_remove_merged": false}, "auto_remove_merged = false\n"},
		{"string", map[string]any{"auto_remove_merged": " False "}, "auto_remove_merged = false\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snap, err := runtimeSnapshotFromConfig(tc.cfg)
			if err != nil {
				t.Fatal(err)
			}
			project, home := t.TempDir(), t.TempDir()
			path, err := projectcache.WriteRuntimeSnapshot(project, home, snap)
			if err != nil {
				t.Fatal(err)
			}
			body, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(body), tc.want) {
				t.Fatalf("snapshot lacks %q:\n%s", tc.want, body)
			}
			read, found, err := projectcache.ReadRuntimeSnapshot(project, home)
			if err != nil || !found || read != snap {
				t.Fatalf("round trip: found=%v err=%v got=%+v want=%+v", found, err, read, snap)
			}
		})
	}
	for _, bad := range []any{"maybe", 1} {
		if _, err := runtimeSnapshotFromConfig(map[string]any{"auto_remove_merged": bad}); err == nil {
			t.Errorf("auto_remove_merged = %v was accepted", bad)
		}
	}
}
