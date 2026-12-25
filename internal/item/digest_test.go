package item_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// raise raises a request in PA as c, addressed to addressee, with fields,
// and returns its key.
func (w *world) raise(c *apitest.Client, kind, addressee string, fields body) string {
	w.t.Helper()
	b := body{"idempotency_key": w.key("raise"), "kind": kind, "addressee": addressee,
		"question": "With a discount code and a gift card, which applies first?",
		"options": []any{
			body{"key": "A", "label": "Discount first", "explanation": "Code, then gift card.", "trade_off": "Matches the terms page"},
			body{"key": "B", "label": "Gift card first", "explanation": "Gift card, then code.", "trade_off": "Contradicts the terms"},
		},
		"recommendation": body{"option": "A", "reason": "Matches the terms."}}
	if len(fields) > 0 {
		b["fields"] = fields
	}
	var out api.DecisionRaiseOut
	c.Call("decision.raise", apitest.P{"ws": apitest.PA}, b).WantStatus(w.t, http.StatusCreated).JSON(w.t, &out)
	return out.Decision.Key
}

// answer answers decision key with option A as lead.
func (w *world) answer(key string) {
	w.t.Helper()
	var d api.DecisionGetOut
	w.lead.Call("decision.get", apitest.P{"key": key}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &d)
	w.lead.Call("decision.answer", apitest.P{"key": key}, body{"idempotency_key": w.key("answer"),
		"expected_version": d.Decision.Version, "kind": "option", "option": "A", "comment": "As the terms say."}).
		WantStatus(w.t, http.StatusCreated)
}

// TestDigestParts (slice 2d plan, sections 5 and 7; R75, R105, R170; guard
// digest_ready): impl-1's session digest lists, part by part, the answer to
// its request, the decision waiting on it, the decisions superseding one
// on its ticket, whether that one blocks it or is about it, and the
// decisions answered about it (R105), once each, its behind ticket, the
// wait it owes, its open item, and the tickets ready for it, each ready row
// with why it is ready and what blocks its next move: the column's limit
// for a ready ticket, the hand-off's move for the ticket it handed off.
// The answer is within 6,144 bytes.
func TestDigestParts(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.setConfig(apitest.PA, func(cfg map[string]any) {
			cfg["columns"] = map[string]any{"in-progress": map[string]any{"wip": 1}}
		})

		asked := w.raise(w.impl, "scope", "role:owner", nil)
		w.answer(asked)
		blocked := w.ticket(w.lead, nil)
		waiting := w.raise(w.rev, "technical", "role:implementer", body{"blocks": []string{blocked}})
		w.added(w.lead, blocked, body{"kind": "actor", "target": "impl-1"})
		held := w.ticket(w.lead, body{"assignees": []string{"impl-1"}})
		old := w.raise(w.rev, "scope", "role:owner", body{"blocks": []string{held}})
		w.answer(old)
		newer := w.raise(w.rev, "scope", "role:owner", body{"supersedes": old, "blocks": []string{held}})
		about := w.raise(w.rev, "scope", "role:owner", body{"about": []string{held}})
		w.answer(about)
		aboutOld := w.raise(w.rev, "scope", "role:owner", body{"about": []string{held}})
		w.answer(aboutOld)
		aboutNewer := w.raise(w.rev, "scope", "role:owner", body{"supersedes": aboutOld})

		worked := w.ticket(w.lead, nil)
		w.walk(worked, "ready")
		w.take(w.impl, worked)
		w.impl.Call("claim.release", apitest.P{"key": worked}, body{}).WantSuccess(t)
		w.impl.Call("entry.append", apitest.P{"key": worked}, body{"idempotency_key": w.key("note"), "type": "note",
			"body": "The rounding is reproduced."}).WantStatus(t, http.StatusCreated)
		ready := w.ticket(w.lead, body{"assignees": []string{"impl-1"}})
		w.walk(ready, "ready")
		handed := w.ticket(w.lead, nil)
		w.walk(handed, "in-progress")
		it := w.item(w.impl, handed, body{"text": "Add the migration"})
		w.handoff(w.impl, handed, body{"stopped_at": "The migration is written; its test is next."}).WantStatus(t, http.StatusCreated)

		var d api.Digest
		w.impl.Call("digest.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &d)
		if d.UsedBytes == 0 || d.UsedBytes > 6144 {
			t.Fatalf("used_bytes %d; want within 6144", d.UsedBytes)
		}
		first := func(name string, p api.DigestPart, call string) api.DigestRow {
			t.Helper()
			if len(p.Rows) == 0 || p.Count < len(p.Rows) || p.Call != call {
				t.Fatalf("%s: %+v; want rows, their count and %q", name, p, call)
			}
			return p.Rows[0]
		}
		if r := first("answered", d.Answers.Answered, "decision.list"); r.Decision != asked || d.Answers.Answered.Count != 1 {
			t.Errorf("answered: %+v; want %s alone", d.Answers.Answered, asked)
		}
		if r := first("waiting", d.Answers.Waiting, "needs.get"); r.Decision != waiting {
			t.Errorf("waiting: %+v; want %s", d.Answers.Waiting, waiting)
		}
		sup := map[string]string{}
		for _, r := range d.Answers.Superseded.Rows {
			sup[r.Decision] = r.Why
		}
		if sup[newer] != "supersedes "+old || sup[about] != "about "+held || sup[aboutOld] != "about "+held ||
			sup[aboutNewer] != "supersedes "+aboutOld || len(sup) != 4 {
			t.Errorf("superseded: %+v; want %s superseding %s, %s and %s about %s, and %s superseding %s",
				d.Answers.Superseded, newer, old, about, aboutOld, held, aboutNewer, aboutOld)
		}
		if r := first("behind", d.Behind, "ticket.list behind=me"); r.Ticket != worked || r.Why != api.BehindWorking || r.By != "impl-1" || r.State != "Ready" {
			t.Errorf("behind: %+v; want %s, %s, by impl-1 in Ready", d.Behind, worked, api.BehindWorking)
		}
		if r := first("my_open_items", d.MyOpenItems, "owed.list section=unblock"); r.Item != it.Item.ID || r.Ticket != handed {
			t.Errorf("my_open_items: %+v; want %s on %s", d.MyOpenItems, it.Item.ID, handed)
		}
		// The call it names lists every open item, a ticket's in one row.
		var all api.OwedListOut
		w.impl.Call("owed.list", apitest.P{"section": "unblock"}, nil).WantStatus(t, http.StatusOK).JSON(t, &all)
		listed := 0
		for _, r := range all.Rows {
			if r.Kind == "items" {
				listed += r.Count
			}
		}
		if listed != d.MyOpenItems.Count {
			t.Errorf("owed.list section=unblock lists %d open items, the digest counts %d", listed, d.MyOpenItems.Count)
		}
		if r := first("owed", d.Owed, "owed.list"); r.Ticket != blocked || d.Owed.Count != 1+d.MyOpenItems.Count {
			t.Errorf("owed: %+v; want the wait on %s, and the open items counted", d.Owed, blocked)
		}
		rows := map[string]api.DigestRow{}
		for _, r := range d.ReadyForMe.Rows {
			rows[r.Ticket] = r
		}
		for key, to := range map[string]string{ready: "to in-progress: ", handed: "to in-review: "} {
			r, ok := rows[key]
			if !ok || r.Why == "" || !strings.HasPrefix(r.Blocks, to) {
				t.Errorf("ready_for_me's %s: %+v; want why and %q…", key, r, to)
			}
		}
		if keys := keysOf(d.ReadyForMe.Rows); !slices.Contains(keys, worked) {
			t.Errorf("ready_for_me: %v; want %s, ready and its role's", keys, worked)
		}
		t.Logf("%s: %d bytes", engine, d.UsedBytes)
	})
}

func keysOf(rows []api.DigestRow) []string {
	out := []string{}
	for _, r := range rows {
		out = append(out, r.Ticket)
	}
	return out
}
