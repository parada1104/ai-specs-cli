package ledger

// The delivery section (ROB-6 S2, C2): one delivery/PR record per branch, inside the
// ledger file as one more section. It is evidence about a branch's integration, read by
// cleanup (S8). The ledger never interprets the provider name: it is stored as given,
// and the caller decides which hosts exist.

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// ErrInvalidDelivery is a delivery write that is not well formed. Nothing is persisted.
var ErrInvalidDelivery = errors.New("ledger: invalid delivery write")

// DeliveryRecord is one branch's delivery evidence. Its JSON keys are the contract.
type DeliveryRecord struct {
	Branch          string `json:"branch"`
	PRURL           string `json:"pr_url"`
	Provider        string `json:"provider"`
	BaseBranch      string `json:"base_branch"`
	ApprovedHeadSHA string `json:"approved_head_sha"`
	MergedSHA       string `json:"merged_sha"`
	TrackerItemID   string `json:"tracker_item_id,omitempty"`
	UpdatedAt       string `json:"updated_at"`
	// ClearedMergedSHA is the merge RecordDelivery dropped in this write because the pull
	// request or the approved commit changed. It is an answer, never stored.
	ClearedMergedSHA string `json:"-"`
}

// DeliverySection is the delivery section of the ledger file.
type DeliverySection struct {
	Items []DeliveryRecord `json:"items"`
}

// DeliveryUpdate is the set of fields one write provides. An empty field is not
// provided and leaves the record's current value unchanged.
type DeliveryUpdate struct {
	PRURL           string
	Provider        string
	BaseBranch      string
	ApprovedHeadSHA string
	MergedSHA       string
	TrackerItemID   string
}

// ValidDeliverySHA reports a full commit id: 40 (SHA-1) or 64 (SHA-256) hex characters.
func ValidDeliverySHA(sha string) bool {
	if len(sha) != 40 && len(sha) != 64 {
		return false
	}
	for _, r := range sha {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F') {
			return false
		}
	}
	return true
}

// validate refuses a write before anything is read or locked: a branch is required,
// at least one field must be provided, and each SHA must be a full commit id.
func (u DeliveryUpdate) validate(branch string) error {
	if branch == "" {
		return fmt.Errorf("%w: branch is empty", ErrInvalidDelivery)
	}
	if u == (DeliveryUpdate{}) {
		return fmt.Errorf("%w: the write provides no field", ErrInvalidDelivery)
	}
	if u.ApprovedHeadSHA != "" && !ValidDeliverySHA(u.ApprovedHeadSHA) {
		return fmt.Errorf("%w: approved_head_sha is not a full commit SHA", ErrInvalidDelivery)
	}
	if u.MergedSHA != "" && !ValidDeliverySHA(u.MergedSHA) {
		return fmt.Errorf("%w: merged_sha is not a full commit SHA", ErrInvalidDelivery)
	}
	return nil
}

// RecordDelivery upserts the provided fields of one branch's record under the ledger's
// lock and atomic write, leaving every other section as it was. It returns the record as
// stored. Every rejected write persists nothing.
func RecordDelivery(loc StoreLocation, branch string, update DeliveryUpdate, now time.Time) (DeliveryRecord, error) {
	branch = strings.TrimSpace(branch)
	if err := update.validate(branch); err != nil {
		return DeliveryRecord{}, err
	}
	update.ApprovedHeadSHA = strings.ToLower(update.ApprovedHeadSHA)
	update.MergedSHA = strings.ToLower(update.MergedSHA)

	var stored DeliveryRecord
	err := withStoreLock(loc.Path, func() error {
		file, _, err := loc.Load()
		if err != nil {
			return err
		}
		at := file.Delivery.indexOf(branch)
		if at < 0 {
			file.Delivery.Items = append(file.Delivery.Items, DeliveryRecord{Branch: branch})
			at = len(file.Delivery.Items) - 1
		}
		row := &file.Delivery.Items[at]
		// A new PR or a new approved tip (a branch reused after a squash merge) makes the
		// stored merge prove nothing about it, so it is cleared unless this write gives one.
		changed := func(stored, given string) bool { return given != "" && given != stored }
		if update.MergedSHA == "" && (changed(row.PRURL, update.PRURL) || changed(row.ApprovedHeadSHA, update.ApprovedHeadSHA)) {
			row.ClearedMergedSHA, row.MergedSHA = row.MergedSHA, ""
		}
		setDeliveryField(&row.PRURL, update.PRURL)
		setDeliveryField(&row.Provider, update.Provider)
		setDeliveryField(&row.BaseBranch, update.BaseBranch)
		setDeliveryField(&row.ApprovedHeadSHA, update.ApprovedHeadSHA)
		setDeliveryField(&row.MergedSHA, update.MergedSHA)
		if update.TrackerItemID != "" {
			row.TrackerItemID = strings.TrimSpace(update.TrackerItemID)
		} else if row.TrackerItemID == "" {
			row.TrackerItemID = uniqueOpenTrackerItemID(file.View(), branch)
		}
		row.UpdatedAt = rfc3339Stamp(now)
		if _, err := loc.Save(file, SectionDelivery); err != nil {
			return err
		}
		stored = *row
		return nil
	})
	if err != nil {
		return DeliveryRecord{}, err
	}
	return stored, nil
}

// ReadDelivery answers one branch's record. The boolean is false when the ledger holds
// no record for the branch; the error means the ledger could not be read at all.
func ReadDelivery(loc StoreLocation, branch string) (DeliveryRecord, bool, error) {
	file, _, err := loc.Load()
	if err != nil {
		return DeliveryRecord{}, false, err
	}
	at := file.Delivery.indexOf(strings.TrimSpace(branch))
	if at < 0 {
		return DeliveryRecord{}, false, nil
	}
	return file.Delivery.Items[at], true, nil
}

// indexOf returns the position of the branch's record, -1 when there is none.
func (s DeliverySection) indexOf(branch string) int {
	for i := range s.Items {
		if s.Items[i].Branch == branch {
			return i
		}
	}
	return -1
}

// uniqueOpenTrackerItemID resolves the branch's single open tracker item id
// when one is unambiguously linked in the ledger.
func uniqueOpenTrackerItemID(view View, branch string) string {
	found := ""
	for _, wt := range view.Worktree.Items {
		if wt.Status != StatusOpen || wt.Identity.Branch != branch {
			continue
		}
		at, ok := view.Tracker.itemAt(wt.ID)
		if !ok {
			continue
		}
		id := strings.TrimSpace(view.Tracker.Items[at].ItemID)
		if id == "" {
			continue
		}
		if found != "" && found != id {
			return ""
		}
		found = id
	}
	return found
}

// setDeliveryField writes a provided field and leaves an unprovided one alone.
func setDeliveryField(field *string, value string) {
	if value != "" {
		*field = value
	}
}
