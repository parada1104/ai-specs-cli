package cli

import (
	"fmt"

	"ai-specs.dev/ai-specs/internal/planledger"
	"ai-specs.dev/ai-specs/internal/sync"
	"ai-specs.dev/worktree-gate/ledger"
)

func init() { sync.LedgerLine = unreadableLedgerLine }

// unreadableLedgerLine says that the project's ledger file cannot be read, "" when it can
// or there is none. It only looks: writing a new one would hide what the file held.
func unreadableLedgerLine(root string) string {
	loaded, err := planledger.Load(root)
	if err == nil || loaded.Path == "" {
		return ""
	}
	return fmt.Sprintf("  ! ledger: %v. It was left as it is: %s.", err, ledger.UnreadableAdvice(loaded.Path))
}
