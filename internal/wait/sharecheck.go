package wait

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"

	"baton/internal/guard"
	"baton/internal/store"
)

var guardReplayApprovalShares = guard.Declare("replay_approval_shares",
	"the wait checks rebuild no approval's shares or leanings from their events, so a row its events do not rebuild passes")

// approvalSharesWant is an approval wait's shares and leanings as their
// events say them, or as their rows hold them: by party, its level and
// sharer; by leaner, the lean, the line and the event that wrote it.
type approvalSharesWant struct {
	Shares   map[string]string
	Leanings map[string]string
}

// ReplayApprovalShares rebuilds every approval's shares and leanings
// (R406 part 4) from approval.shared and approval.leaned, in sequence
// order, and compares them with shared_with's and leaning's rows of
// subject approval. A share is its party's last level, by that event's
// actor, with neither by_kind nor confirm (an approval's share sets
// neither); a leaning is its leaner's last lean and line, at that event's
// sequence number. A redacted approval.leaned carries the marker alone,
// so the leaning it wrote is compared by that event only (its line is the
// redaction's); a redacted approval.shared leaves its wait's shares to the
// redaction's record.
func ReplayApprovalShares(ctx context.Context, q store.Queryer) error {
	if guardReplayApprovalShares.Off() {
		return nil
	}
	want := map[string]*approvalSharesWant{}
	got := map[string]*approvalSharesWant{}
	of := func(m map[string]*approvalSharesWant, ws int64, id string) *approvalSharesWant {
		k := fmt.Sprintf("%d:%s", ws, id)
		if m[k] == nil {
			m[k] = &approvalSharesWant{Shares: map[string]string{}, Leanings: map[string]string{}}
		}
		return m[k]
	}
	redactedShares := map[string]bool{}
	redacted := func(seq int64) string { return fmt.Sprintf("at seq %d, redacted", seq) }
	var errs []error
	bad := func(key, format string, args ...any) {
		if len(errs) < 20 {
			errs = append(errs, fmt.Errorf("approval wait %s: %s", key, fmt.Sprintf(format, args...)))
		}
	}
	rows, err := q.QueryContext(ctx, `SELECT workspace_id, seq, type, object_id, actor_id, payload, redacted FROM event
		WHERE object_type = ? AND type IN (?, ?) ORDER BY workspace_id, seq`, ObjectType, EventApprovalShared, EventApprovalLeaned)
	if err != nil {
		return err
	}
	for rows.Next() {
		var ws, seq, red int64
		var typ, id, actor, payload string
		if err := rows.Scan(&ws, &seq, &typ, &id, &actor, &payload, &red); err != nil {
			rows.Close()
			return err
		}
		w := of(want, ws, id)
		switch {
		case typ == EventApprovalShared && red == 1:
			redactedShares[fmt.Sprintf("%d:%s", ws, id)] = true
		case typ == EventApprovalShared:
			var p approvalSharedPayload
			if err := json.Unmarshal([]byte(payload), &p); err != nil {
				bad(fmt.Sprintf("%d:%s", ws, id), "approval.shared at seq %d: %v", seq, err)
				continue
			}
			for _, e := range p.To {
				w.Shares[e] = p.Level + " by " + actor
			}
		case red == 1:
			w.Leanings[actor] = redacted(seq)
		default:
			var p approvalLeanedPayload
			if err := json.Unmarshal([]byte(payload), &p); err != nil {
				bad(fmt.Sprintf("%d:%s", ws, id), "approval.leaned at seq %d: %v", seq, err)
				continue
			}
			w.Leanings[actor] = fmt.Sprintf("%s %q at seq %d", p.Lean, p.Line, seq)
		}
	}
	if err := rows.Close(); err != nil {
		return err
	}
	sh, err := q.QueryContext(ctx, `SELECT workspace_id, subject_id, party, level, shared_by, by_kind, confirm FROM shared_with WHERE subject = ?`, subjectApproval)
	if err != nil {
		return err
	}
	for sh.Next() {
		var ws, byKind, confirm int64
		var id, party, level, by string
		if err := sh.Scan(&ws, &id, &party, &level, &by, &byKind, &confirm); err != nil {
			sh.Close()
			return err
		}
		v := level + " by " + by
		if byKind == 1 {
			v += " by_kind"
		}
		if confirm == 1 {
			v += " confirm"
		}
		of(got, ws, id).Shares[party] = v
	}
	if err := sh.Close(); err != nil {
		return err
	}
	le, err := q.QueryContext(ctx, `SELECT workspace_id, subject_id, actor_id, COALESCE(option_key, ''), line, seq FROM leaning WHERE subject = ?`, subjectApproval)
	if err != nil {
		return err
	}
	for le.Next() {
		var ws, seq int64
		var id, actor, lean, line string
		if err := le.Scan(&ws, &id, &actor, &lean, &line, &seq); err != nil {
			le.Close()
			return err
		}
		v := fmt.Sprintf("%s %q at seq %d", lean, line, seq)
		if w := want[fmt.Sprintf("%d:%s", ws, id)]; w != nil && w.Leanings[actor] == redacted(seq) {
			v = redacted(seq)
		}
		of(got, ws, id).Leanings[actor] = v
	}
	if err := le.Close(); err != nil {
		return err
	}
	keys := map[string]bool{}
	for k := range want {
		keys[k] = true
	}
	for k := range got {
		keys[k] = true
	}
	sorted := make([]string, 0, len(keys))
	for k := range keys {
		sorted = append(sorted, k)
	}
	sort.Strings(sorted)
	empty := &approvalSharesWant{Shares: map[string]string{}, Leanings: map[string]string{}}
	for _, k := range sorted {
		w, g := want[k], got[k]
		if w == nil {
			w = empty
		}
		if g == nil {
			g = empty
		}
		if !redactedShares[k] && !reflect.DeepEqual(w.Shares, g.Shares) {
			bad(k, "shared_with holds %v; its events say %v", g.Shares, w.Shares)
		}
		if !reflect.DeepEqual(w.Leanings, g.Leanings) {
			bad(k, "leaning holds %v; its events say %v", g.Leanings, w.Leanings)
		}
	}
	return errors.Join(errs...)
}
