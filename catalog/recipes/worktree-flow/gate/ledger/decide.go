package ledger

import (
	"errors"
	"fmt"
	"time"
)

// DecisionChoices is the closed human-answer vocabulary (design decisions[]).
var DecisionChoices = []string{"local", "remote", "code", "git", "exempt", "continue"}

// Recommend names the reconciliation choice the evidence itself supports (S7).
// The value the most available sides name wins; ties go to the side that named it
// first in the order remote, local, code, git, because that is the order of
// authority the conflict already prints. With no available side it recommends
// `continue` instead of inventing a winner. It is pure: it reads the four sides
// and never decides on the human's behalf.
func Recommend(ev Evidence) (choice, why string) {
	sides := []struct{ name, value string }{
		{"remote", ev.Remote}, {"local", ev.Local}, {"code", ev.Code}, {"git", ev.Git},
	}
	counts := map[string]int{}
	// first is the highest-authority side that named a value: it is the choice a
	// human records, and it breaks a tie between values the same way.
	first := map[string]string{}
	var order []string
	available := 0
	for _, side := range sides {
		if side.value == "" {
			continue
		}
		available++
		if counts[side.value] == 0 {
			order = append(order, side.value)
			first[side.value] = side.name
		}
		counts[side.value]++
	}
	if available == 0 {
		return "continue", "no evidence side is available"
	}
	best := order[0]
	for _, value := range order[1:] {
		if counts[value] > counts[best] {
			best = value
		}
	}
	return first[best], fmt.Sprintf("%d of %d available sides name %s", counts[best], available, best)
}

// Persist errors. Persisting a human answer fails closed: the caller must exit 2
// rather than pretend the answer was recorded.
var (
	ErrInvalidDecision = errors.New("ledger: invalid human decision")
	ErrUnknownChoice   = errors.New("ledger: unknown human choice")
)

// DecisionRequest is the --decide payload. Only a human answer is accepted here:
// the machine-written kinds open/close/link go through the store API directly.
type DecisionRequest struct {
	Checkpoint string `json:"checkpoint"`
	Kind       string `json:"kind"`
	Choice     string `json:"choice"`
	Note       string `json:"note"`
}

// Normalize fills the defaults a host is allowed to omit: an unnamed kind is an
// adjudication, because --decide is the human conflict answer.
func (r DecisionRequest) Normalize() DecisionRequest {
	if r.Kind == "" {
		r.Kind = DecisionAdjudicate
	}
	return r
}

// Validate rejects anything that is not a well-formed, legal human decision.
func (r DecisionRequest) Validate() error {
	if !ValidCheckpoint(r.Checkpoint) {
		return fmt.Errorf("%w: checkpoint %q", ErrInvalidDecision, r.Checkpoint)
	}
	if r.Kind != DecisionAdjudicate && r.Kind != DecisionOptOut {
		return fmt.Errorf("%w: kind %q", ErrInvalidDecision, r.Kind)
	}
	if !contains(DecisionChoices, r.Choice) {
		return fmt.Errorf("%w: %q", ErrUnknownChoice, r.Choice)
	}
	return nil
}

// PersistDecision appends the human answer to the single open item for key and
// clears its current conflict snapshot, all under the ledger lock. An opt-out is the
// one answer that does not need an existing item (A5): a fresh binding records it as
// a scoped opt-out instead of inventing a tracked item. It otherwise fails closed on
// a missing key, a collided identity, a corrupt ledger, or an invalid request, so the
// CLI can exit 2.
//
// Repeating a decline that already stands writes nothing and returns the zero Decision.
//
// The answer is the tracker section's row; the file is written once (L14).
func PersistDecision(loc StoreLocation, key string, req DecisionRequest, now time.Time) (Decision, error) {
	req = req.Normalize()
	if err := req.Validate(); err != nil {
		return Decision{}, err
	}
	// An identity-less answer has no durable key and is never recorded (A2/A5).
	if key == "" {
		return Decision{}, fmt.Errorf("%w: empty identity key", ErrInvalidDecision)
	}
	stamp := rfc3339Stamp(now)
	persisted := newDecision(req, stamp)
	err := withStoreLock(loc.Path, func() error {
		file, _, err := loc.Load()
		if err != nil {
			return err
		}
		view := file.View()
		item, err := view.Primary(key)
		if errors.Is(err, ErrNoPrimary) && req.Kind == DecisionOptOut {
			// No checkpoint of its own: only a lifecycle decline makes this one redundant.
			if view.scopedOptOutStands(key, "") {
				persisted = Decision{}
				return nil
			}
			// A fresh binding has no item yet (A5): record the explicit human opt-out
			// on its own, without inventing an item `always` would then call satisfied.
			file.Tracker.OptOuts = append(file.Tracker.OptOuts, ScopedOptOut{
				Key: key, Checkpoint: persisted.Checkpoint, Scope: persisted.Scope,
				Choice: persisted.Choice, At: persisted.At,
			})
			_, saveErr := loc.Save(file, SectionTracker)
			return saveErr
		}
		if err != nil {
			return err
		}
		if req.Kind == DecisionOptOut && item.Declined() {
			persisted = Decision{}
			return nil
		}
		if err := file.Tracker.AppendDecision(item.ID, persisted); err != nil {
			return err
		}
		clearConflict(&file.Tracker, item.ID)
		if req.Kind == DecisionAdjudicate {
			// An adjudication is the one human act that clears a tracker.none
			// exemption (DW1): file removal never revokes the store record.
			clearExemption(&file.Tracker, item.ID)
		}
		_, saveErr := loc.Save(file, SectionTracker)
		return saveErr
	})
	if err != nil {
		return Decision{}, err
	}
	return persisted, nil
}

// newDecision builds the append-only record for a human answer. An opt-out is
// lifecycle-scoped: the decline covers the current identity/change, so later
// checkpoints do not re-prompt, while its answered checkpoint is kept as the audit
// trail. An adjudication stays checkpoint-scoped.
func newDecision(req DecisionRequest, stamp string) Decision {
	d := Decision{At: stamp, Checkpoint: req.Checkpoint, Kind: req.Kind, Choice: req.Choice, Note: req.Note}
	if req.Kind == DecisionOptOut {
		d.Scope = ScopeLifecycle
	}
	return d
}

// clearConflict drops the current conflict snapshot: once a human adjudicates,
// the conflict is no longer current.
func clearConflict(s *Store, id string) {
	for i := range s.Items {
		if s.Items[i].ID == id {
			s.Items[i].Conflict = nil
		}
	}
}

// clearExemption revokes a tracker.none exemption on the item with id. Only a
// persisted human adjudication reaches here; no grade ever auto-revokes one.
func clearExemption(s *Store, id string) {
	for i := range s.Items {
		if s.Items[i].ID == id {
			s.Items[i].Exemption = ""
		}
	}
}
