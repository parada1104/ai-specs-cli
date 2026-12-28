package ledger

// The standing tracker answer of a branch. A link and a decline can follow each other,
// so what a branch owes is the LAST answer, not whether an old one is still on file.
// Every reader (the grade, `changes status`, `--coverage`) asks here, so they agree.

import (
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// The standing answers a branch can have.
const (
	AnswerNone = "none"
	AnswerLink = "link"
	AnswerSkip = "skip"
	// AnswerAbandoned holds until the branch gets commits after the close.
	AnswerAbandoned = "abandoned"
)

// closeChoiceAbandon is the choice of a close that claims no merge.
const closeChoiceAbandon = "abandon"

// StandingAnswer is the answer that counts today for the branch.
func (v View) StandingAnswer(commonDir, branch string) string {
	if open := v.OpenItemsForBranch(commonDir, branch); len(open) > 0 {
		switch {
		case open[0].Declined():
			return AnswerSkip
		case open[0].ProviderBacked():
			return AnswerLink
		}
		return AnswerNone
	}
	if v.Tracker.declinedBranch(commonDir, branch) {
		return AnswerSkip
	}
	if _, stands := v.Worktree.Abandoned(commonDir, branch); stands {
		return AnswerAbandoned
	}
	return AnswerNone
}

// Declined reports whether the row's last answer is a decline of its whole lifecycle.
func (i Item) Declined() bool {
	return standingOptOut(i, func(d Decision) bool { return d.Scope == ScopeLifecycle })
}

// standingOptOut reports whether the item has an opt-out that covers accepts and that no
// later link replaced.
func standingOptOut(item Item, covers func(Decision) bool) bool {
	declined := false
	for _, d := range item.Decisions {
		switch d.Kind {
		case DecisionLink:
			declined = false
		case DecisionOptOut:
			declined = declined || covers(d)
		}
	}
	return declined
}

// declinedBranch reports whether the branch, or any change of it, has a standing decline
// recorded with no row.
func (s Store) declinedBranch(commonDir, branch string) bool {
	base := IdentityKey(commonDir, branch, "")
	for _, o := range s.OptOuts {
		if o.Superseded == "" && o.Scope == ScopeLifecycle && (o.Key == base || strings.HasPrefix(o.Key, base+"\x1f")) {
			return true
		}
	}
	return false
}

// supersedeOptOuts marks the declines a link just replaced. A branch-level row answers for
// the whole branch; the row of one change answers for that change and the branch. The
// record is kept, because it is the audit trail.
func (s *Store) supersedeOptOuts(ident ItemIdentity, at string) {
	base := IdentityKey(ident.CommonDir, ident.Branch, "")
	for i := range s.OptOuts {
		o := &s.OptOuts[i]
		covered := o.Key == base || o.Key == ident.Key() || (ident.Change == "" && strings.HasPrefix(o.Key, base+"\x1f"))
		if o.Superseded == "" && covered {
			o.Superseded = at
		}
	}
}

// scopedOptOutStands reports whether an identity with no open row declined checkpoint. A
// change also honours the decline recorded for its branch, unless the branch has a row.
func (v View) scopedOptOutStands(key, checkpoint string) bool {
	if v.HasScopedOptOut(key, checkpoint) {
		return true
	}
	parts := strings.SplitN(key, "\x1f", 3)
	return len(parts) == 3 && len(v.OpenItemsForBranch(parts[0], parts[1])) == 0 &&
		v.HasScopedOptOut(IdentityKey(parts[0], parts[1], ""), checkpoint)
}

// Abandoned reports whether the branch's last row was closed as abandoned, and whether
// that still settles it: a commit made after the close is new work that owes an answer.
func (s WorktreeStore) Abandoned(commonDir, branch string) (abandoned, stands bool) {
	_, d, ok := s.abandonedRow(commonDir, branch)
	return ok, ok && noCommitsSince(commonDir, branch, d)
}

// abandonedRow is the branch's last row when it was closed as abandoned and none is open.
func (s WorktreeStore) abandonedRow(commonDir, branch string) (string, WorktreeDecision, bool) {
	last := -1
	for i, row := range s.Items {
		if row.Identity.CommonDir != commonDir || row.Identity.Branch != branch {
			continue
		}
		if row.Status == StatusOpen {
			return "", WorktreeDecision{}, false
		}
		last = i
	}
	if last < 0 || len(s.Items[last].Decisions) == 0 {
		return "", WorktreeDecision{}, false
	}
	d := s.Items[last].Decisions[len(s.Items[last].Decisions)-1]
	return s.Items[last].ID, d, d.Kind == DecisionClose && d.Choice == closeChoiceAbandon
}

// noCommitsSince reports whether the branch holds nothing the close did not see. A close
// written before the tip was recorded is compared by commit time. What git cannot answer
// does not settle anything.
func noCommitsSince(commonDir, branch string, d WorktreeDecision) bool {
	ref := "refs/heads/" + branch
	if d.Tip != "" {
		_, ok := gitIn(commonDir, "merge-base", "--is-ancestor", ref, d.Tip)
		return ok
	}
	closed, err := time.Parse(time.RFC3339, d.At)
	if err != nil {
		return false
	}
	out, ok := gitIn(commonDir, "log", "-1", "--format=%ct", ref, "--")
	seconds, err := strconv.ParseInt(out, 10, 64)
	return ok && err == nil && seconds <= closed.Unix()
}

// branchTip is the commit the branch points to, "" when it does not exist.
func branchTip(commonDir, branch string) string {
	out, _ := gitIn(commonDir, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch+"^{commit}")
	return out
}

func gitIn(commonDir string, args ...string) (string, bool) {
	out, err := exec.Command("git", append([]string{"--git-dir", commonDir}, args...)...).Output()
	return strings.TrimSpace(string(out)), err == nil
}

// abandonedOnLiveBranch reports whether row is what still settles a branch that exists:
// archiving it would make the branch owe an item again.
func (s WorktreeStore) abandonedOnLiveBranch(row WorktreeItem) bool {
	id, _, ok := s.abandonedRow(row.Identity.CommonDir, row.Identity.Branch)
	return ok && id == row.ID && branchTip(row.Identity.CommonDir, row.Identity.Branch) != ""
}

// UnreadableAdvice is what a person can do about a ledger file that cannot be read. No
// command repairs it: rebuilding it would invent the answers it held.
func UnreadableAdvice(path string) string {
	return "ai-specs sync does not repair it. Restore a copy of " + path +
		", or move it aside (mv " + shellQuote(path) + " " + shellQuote(path+".broken") +
		") to start an empty ledger and link the open work again"
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}
