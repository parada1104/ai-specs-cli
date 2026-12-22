package obsidian

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	shared "ai-specs.dev/worktree-gate/shared"
)

// The vault name is personal: two people on one project can keep their notes in
// differently named vaults. It lives next to the other per-clone state in the git
// common directory, so every worktree sees it and git never does; outside git it
// goes to ai-specs/.internal/, which ai-specs/.gitignore already excludes.

type localConfig struct {
	Vault string `json:"vault"`
}

func localPath(root string) string {
	if dir := shared.GitCommonDir(root); dir != "" {
		return filepath.Join(dir, "ai-specs", "vault.json")
	}
	return filepath.Join(root, "ai-specs", ".internal", "vault.json")
}

// VaultName returns the vault chosen on this machine for the project, or "".
func VaultName(root string) (string, error) {
	file := localPath(root)
	raw, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var cfg localConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return "", fmt.Errorf("%s is damaged (%v); choose the vault again with: ai-specs vault use \"<vault name>\"", file, err)
	}
	return cfg.Vault, nil
}

// SaveVaultName records the vault chosen on this machine for the project.
func SaveVaultName(root, name string) error {
	name = strings.TrimSpace(name)
	if name == "" || strings.ContainsAny(name, "\n\r\x00") {
		return errors.New("the vault name is empty or has a line break")
	}
	raw, err := json.Marshal(localConfig{Vault: name})
	if err != nil {
		return err
	}
	file := localPath(root)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(file), ".vault-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, werr := tmp.Write(append(raw, '\n'))
	if err := errors.Join(werr, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), file)
}
