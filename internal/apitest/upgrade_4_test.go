package apitest

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/app"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// slice2cWorld is slice 2c's world, at migration 08007, which the owner's
// Baton runs when slice 4 is installed (slice 4 plan, section 7; ruling
// 28): made by scripts/make-upgrade-fixture.sh at a slice 2c commit, which
// its meta names, from that commit's demo/slice-2c.sh --keep and
// scripts/upgrade-worlds/4.sh.
var slice2cWorld = &fixtureSpec{path: "testdata/2c-world.json", migration: 8007,
	tables: []string{"actor", "workspace", "provisioning_grant", "connection", "credential", "session", "enrolment_request", "membership",
		"ticket", "ticket_label", "ticket_assignee", "summary", "decision", "decision_about", "decision_answer", "entry", "wait", "item",
		"link", "proposal", "event", "event_audience", "idempotency", "security_event", "session_seen", "credential_use", "read_marker"},
	deferred: map[string][]string{"actor": {"grant_id"}, "connection": {"request_id"}, "entry": {"superseded_by"},
		"decision": {"superseded_by_id", "reclassified_to_id"}, "ticket": {"parent_id"}},
	// The migrations slice 4's plan, section 3, names.
	next: []int64{8100, 8101, 8102, 8103, 8104}}

// quotedAttachment is the attachment id slice 4's world quotes before any
// attachment exists (scripts/upgrade-worlds/4.sh).
const quotedAttachment = "at_01JBAAAAAAAAAAAAAAAAAAAAAA"

// TestUpgradeFrom2cWorld: the owner's Baton is at 08007 when slice 4 is
// installed (slice 4 plan, section 7; rulings 16, 28 and 34). On 2c's
// world, baton migrate --plan lists 08100 to 08104 and no event is
// written; the chains and every check pass, attachment_ref is empty and
// attachment_ref_start holds each workspace's loaded head; each workspace
// has rulesets 1 and 2; an event takes no change but the marker's shape;
// the texts holding images, external and attachment: alike, are byte for
// byte as loaded and their reads list no refs; editing the summary's notes
// as they stand gets invalid_reference for the attachment: image, which
// passes once put in a code span, the bare reference in prose being no
// picture; baton audit verify passes; and the residue scan finds nothing
// on the loaded or the migrated database.
func TestUpgradeFrom2cWorld(t *testing.T) {
	fx := readFixture(t, slice2cWorld)
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		w, events := upgradedWorld(t, engine, fx)
		q := w.Store().R

		// No event is added: every stream's head is the fixture's.
		if events != len(fx.Tables["event"]) || events != fx.Meta.Events {
			t.Fatalf("after loading there are %d events; the fixture holds %d", events, fx.Meta.Events)
		}
		for _, row := range fx.Tables["workspace"] {
			key := text(row, "key")
			if h := streamHead(t, q, w.WS(key)); h.seq != num(t, row, "event_seq") || h.hash != text(row, "head_hash") {
				t.Fatalf("%s's head is %+v; the fixture's is %d", key, h, num(t, row, "event_seq"))
			}
		}
		verifyChains(t, q)
		w.Check(t)

		// 08100: no reference is recorded, and each workspace's start is
		// its head as loaded.
		var refs int
		if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM attachment_ref").Scan(&refs); err != nil {
			t.Fatal(err)
		}
		if refs != 0 {
			t.Errorf("attachment_ref holds %d rows after the upgrade", refs)
		}
		for _, row := range fx.Tables["workspace"] {
			var start int64
			if err := q.QueryRowContext(ctx, "SELECT seq FROM attachment_ref_start WHERE workspace_id = ?", num(t, row, "id")).Scan(&start); err != nil {
				t.Fatalf("%s's attachment_ref_start: %v", text(row, "key"), err)
			}
			if start != num(t, row, "event_seq") {
				t.Errorf("%s's attachment_ref_start is %d; its loaded head is %d", text(row, "key"), start, num(t, row, "event_seq"))
			}
			// 08101: rulesets 1 and 2, the workspace at 2.
			var sets, version int64
			if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM lint_ruleset WHERE workspace_id = ? AND version IN (1, 2)", num(t, row, "id")).
				Scan(&sets); err != nil {
				t.Fatal(err)
			}
			if err := q.QueryRowContext(ctx, "SELECT lint_version FROM workspace WHERE id = ?", num(t, row, "id")).Scan(&version); err != nil {
				t.Fatal(err)
			}
			if sets != 2 || version != 2 {
				t.Errorf("%s has %d of rulesets 1 and 2, and is at %d", text(row, "key"), sets, version)
			}
		}
		// 08104: an event takes no change but the marker's shape.
		if _, err := w.Store().W.ExecContext(ctx, "UPDATE event SET payload = '{\"edited\":true}' WHERE workspace_id = ? AND seq = 1",
			w.WS(PA)); err == nil {
			t.Error("an event's payload was rewritten to something that is no marker")
		}

		// The texts holding images are as loaded, and their reads list no
		// refs.
		arcs := ""
		for _, row := range fx.Tables["summary"] {
			if strings.Contains(text(row, "notes"), "attachment:"+quotedAttachment) {
				var notes string
				if err := q.QueryRowContext(ctx, "SELECT notes FROM summary WHERE workspace_id = ? AND ticket_id = ?", num(t, row, "workspace_id"),
					text(row, "ticket_id")).Scan(&notes); err != nil {
					t.Fatal(err)
				}
				if notes != text(row, "notes") {
					t.Errorf("the summary's notes changed in the upgrade:\n%q\nwant\n%q", notes, text(row, "notes"))
				}
				if err := q.QueryRowContext(ctx, `SELECT w.key || '-' || CAST(t.number AS TEXT) FROM ticket t JOIN workspace w ON w.id = t.workspace_id
					WHERE t.workspace_id = ? AND t.id = ?`, num(t, row, "workspace_id"), text(row, "ticket_id")).Scan(&arcs); err != nil {
					t.Fatal(err)
				}
			}
		}
		if arcs == "" {
			t.Fatal("the fixture has no summary quoting an attachment: image; scripts/upgrade-worlds/4.sh writes one")
		}
		images := 0
		for _, row := range fx.Tables["entry"] {
			b := text(row, "body")
			if !strings.Contains(b, "![") {
				continue
			}
			images++
			var got string
			if err := q.QueryRowContext(ctx, "SELECT body FROM entry WHERE id = ?", text(row, "id")).Scan(&got); err != nil {
				t.Fatal(err)
			}
			if got != b {
				t.Errorf("entry %s's body changed in the upgrade", text(row, "id"))
			}
		}
		if images < 2 {
			t.Fatalf("the fixture holds %d notes with images; scripts/upgrade-worlds/4.sh writes two", images)
		}
		var sum api.SummaryGetOut
		w.Lead().Call("summary.get", P{"key": arcs}, nil).WantStatus(t, http.StatusOK).JSON(t, &sum)
		if len(sum.Refs) != 0 {
			t.Errorf("summary.get lists refs %+v", sum.Refs)
		}
		var entries api.EntryListOut
		w.Lead().Call("entry.list", P{"key": arcs}, nil).WantStatus(t, http.StatusOK).JSON(t, &entries)
		if len(entries.Refs) != 0 {
			t.Errorf("entry.list lists refs %+v", entries.Refs)
		}

		// Editing the notes as they stand: the attachment: image is
		// resolved, and refused; in a code span it is quoted, and the bare
		// reference in prose was never a picture.
		notes := sum.Summary.Notes + "\n\nOne more line."
		p := w.Lead().Call("summary.update", P{"key": arcs}, map[string]any{"expected_version": sum.Summary.Version, "notes": notes}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
		if !strings.Contains(p.Field, "notes") || !strings.Contains(p.Fix, "code span") {
			t.Errorf("the refusal names %q with the fix %q", p.Field, p.Fix)
		}
		quoted := strings.Replace(notes, "![x](attachment:"+quotedAttachment+")", "`![x](attachment:"+quotedAttachment+")`", 1)
		w.Lead().Call("summary.update", P{"key": arcs}, map[string]any{"expected_version": sum.Summary.Version, "notes": quoted}).
			WantStatus(t, http.StatusOK)
		w.Check(t)

		st := w.OpenReadOnly(t)
		r, err := app.AuditVerify(ctx, st, w.Config())
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range r.Streams {
			if s.Err != nil {
				t.Errorf("baton audit verify: %s: %v", s.Name, s.Err)
			}
		}
		for _, c := range r.Checks {
			if c.Err != nil {
				t.Errorf("baton audit verify: %s: %v", c.Name, c.Err)
			}
		}
		residueScanMigrated(t, engine, w.cfg.DSN(), "2c world")
	})
}
