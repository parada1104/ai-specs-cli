package sync

import (
	"os"
	"testing"

	"ai-specs.dev/ai-specs/internal/credentials"
)

// S2: process env > ai-specs.env > global credentials, for every resolver caller.
func TestGatewayEnvValuePrecedence(t *testing.T) {
	t.Setenv("AI_SPECS_HOME", t.TempDir())
	root := t.TempDir()
	store := credentials.Store{Dir: credentials.DefaultDir()}
	for name, value := range map[string]string{"ALL": "from-store", "FILE_AND_STORE": "from-store", "STORE_ONLY": "from-store"} {
		if err := store.Set(name, value); err != nil {
			t.Fatal(err)
		}
	}
	env := "ALL=from-file\nFILE_AND_STORE=from-file\nFILE_ONLY=from-file\n"
	if err := os.WriteFile(HarnessEnvPath(root), []byte(env), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ALL", "from-process")
	t.Setenv("FILE_AND_STORE", "  ") // blank process value does not shadow
	for name, want := range map[string]string{
		"ALL":            "from-process",
		"FILE_AND_STORE": "from-file",
		"FILE_ONLY":      "from-file",
		"STORE_ONLY":     "from-store",
		"NOWHERE":        "",
	} {
		if got := GatewayEnvValue(root, name); got != want {
			t.Errorf("GatewayEnvValue(%s) = %q, want %q", name, got, want)
		}
	}
}
