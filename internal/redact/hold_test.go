package redact_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestOccurrenceEventHeldByItsObject (R165's RR1-G4): for each kind of
// object no redaction changes, the object holds the words a ticket's title
// holds. The plan lists the object's event with the object's field in
// edit_first, and the apply refuses the event, its fix to edit the object
// first, so no event reads the marker while the object keeps the words.
// Once the object is edited, the plan lists its events with nothing held,
// and the apply takes them alone, their earlier values made the marker:
// no column of any table holds the words, and every check passes. Guard
// redact_occurrence_hold.
func TestOccurrenceEventHeldByItsObject(t *testing.T) {
	type world = *apitest.World
	cases := []struct {
		name, object, field string
		// place puts the words in the object and answers the workspace the
		// ticket is in and the object's id as edit_first names it.
		place func(t *testing.T, w world) (ws, id string)
		// edit takes the words out of the object; nil when no operation
		// does.
		edit func(t *testing.T, w world, id string)
	}{
		{"lint rule", "lint_rule", "reason", func(t *testing.T, w world) (string, string) {
			var out api.LintRuleAddOut
			w.Lead().Call("lint_rule.add", apitest.P{"ws": apitest.PA}, body{"rule": "cabinet-host", "kind": "literal",
				"pattern": "cabinet.example.org", "reason": "Since " + otter + " moved."}).WantStatus(t, http.StatusCreated).JSON(t, &out)
			return apitest.PA, out.Rule.ID
		}, func(t *testing.T, w world, id string) {
			w.Lead().Call("lint_rule.update", apitest.P{"ws": apitest.PA, "id": id}, body{"expected_version": 1,
				"reason": "Cabinet hosts stay out of tickets."}).WantStatus(t, http.StatusOK)
		}},
		{"allow entry", "lint_allow", "reason", func(t *testing.T, w world) (string, string) {
			var out api.LintAllowAddOut
			w.Lead().Call("lint_allow.add", apitest.P{"ws": apitest.PA}, body{"rule": "home-path", "kind": "literal",
				"pattern": "/home/app/", "reason": "Since " + otter + " moved."}).WantStatus(t, http.StatusCreated).JSON(t, &out)
			return apitest.PA, out.Allow.ID
		}, func(t *testing.T, w world, id string) {
			w.Lead().Call("lint_allow.update", apitest.P{"ws": apitest.PA, "id": id}, body{"expected_version": 1,
				"reason": "The container's own home."}).WantStatus(t, http.StatusOK)
		}},
		// The focus's release name is a setting at the arcs permission's
		// edit level, as the config is an admin's (R204, AC-G3).
		{"focus", "focus", "body", func(t *testing.T, w world) (string, string) {
			w.Lead().Call("focus.change", apitest.P{"ws": apitest.PA}, body{"expected_version": 0,
				"release": body{"name": "Release " + otter}}).WantStatus(t, http.StatusOK)
			return apitest.PA, apitest.PA
		}, func(t *testing.T, w world, _ string) {
			w.Lead().Call("focus.change", apitest.P{"ws": apitest.PA}, body{"expected_version": 1,
				"release": body{"name": "Release 1.4"}}).WantStatus(t, http.StatusOK)
		}},
		{"config", "config", "config", func(t *testing.T, w world) (string, string) {
			changeConfig(t, w, func(labels []any) []any { return append(labels, otter) })
			return apitest.PA, apitest.PA
		}, func(t *testing.T, w world, _ string) {
			changeConfig(t, w, func(labels []any) []any {
				var out []any
				for _, l := range labels {
					if l != otter {
						out = append(out, l)
					}
				}
				return out
			})
		}},
		{"member", "member", "roles", func(t *testing.T, w world) (string, string) {
			w.Agent("impl-1", "box-a", "implementer")
			w.Lead().Call("member.update", apitest.P{"ws": apitest.PA, "handle": "impl-1"}, body{"expected_version": memberVersion(t, w, "impl-1"),
				"roles": []string{"implementer", otter}}).WantStatus(t, http.StatusOK)
			return apitest.PA, "impl-1"
		}, func(t *testing.T, w world, id string) {
			w.Lead().Call("member.update", apitest.P{"ws": apitest.PA, "handle": id}, body{"expected_version": memberVersion(t, w, id),
				"roles": []string{"implementer"}}).WantStatus(t, http.StatusOK)
		}},
	}
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				w := apitest.New(t, engine)
				lead := w.Lead()
				ws, id := c.place(t, w)
				var tk api.TicketCreateOut
				lead.Call("ticket.create", apitest.P{"ws": ws}, body{"idempotency_key": "h:target", "title": otter}).
					WantStatus(t, http.StatusCreated).JSON(t, &tk)
				target := body{"object": "ticket", "id": tk.Ticket.Key, "field": "title"}
				plan := func() (api.RedactionPlanOut, []int64) {
					var plan api.RedactionPlanOut
					lead.Call("redaction.plan", apitest.P{"ws": ws}, body{"targets": []any{target}}).WantStatus(t, http.StatusOK).JSON(t, &plan)
					var events []int64
					for _, o := range plan.Occurrences {
						t.Logf("occurrence: %s %s %q seq %d needs %+v edit_first %+v", o.Object, o.ID, o.Field, o.Seq, o.Needs, o.EditFirst)
						if o.Seq != 0 {
							events = append(events, o.Seq)
						}
					}
					return plan, events
				}
				first, events := plan()
				held := false
				for _, o := range first.Occurrences {
					for _, h := range o.EditFirst {
						held = held || h == api.RedactionHold{Object: c.object, ID: id, Field: c.field}
					}
				}
				if !held || len(events) == 0 {
					t.Fatalf("the plan lists %d events, none holding %s %s's %s in edit_first", len(events), c.object, id, c.field)
				}
				// The event would read the marker while the object keeps the
				// words: refused, the fix to edit the object first.
				p := lead.Call("redaction.apply", apitest.P{"ws": ws}, body{"targets": []any{target}, "events": events, "reason": "a cabinet",
					"as_of_seq": first.AsOfSeq, "idempotency_key": "h:held"}).WantProblem(t, http.StatusUnprocessableEntity, "invalid_reference")
				if p.Field != "events" || !strings.Contains(p.Detail, c.object+" "+id+"'s "+c.field) || !strings.Contains(p.Fix, "Edit it first") {
					t.Errorf("the held event: %s %q %q", p.Field, p.Detail, p.Fix)
				}
				if c.edit == nil {
					w.Check(t)
					return
				}
				// Edited, the object's events go alone.
				c.edit(t, w, id)
				again, events := plan()
				for _, o := range again.Occurrences {
					if len(o.EditFirst) > 0 || len(o.Needs) > 0 {
						t.Errorf("after the edit, event %d still holds %+v %+v", o.Seq, o.EditFirst, o.Needs)
					}
				}
				if len(events) == 0 {
					t.Fatal("after the edit the plan lists no event holding the words")
				}
				lead.Call("redaction.apply", apitest.P{"ws": ws}, body{"targets": []any{target}, "events": events, "reason": "a cabinet",
					"as_of_seq": again.AsOfSeq, "idempotency_key": "h:edited"}).WantStatus(t, http.StatusCreated)
				if held := tablesHolding(t, w, engine, otter); len(held) > 0 {
					t.Errorf("after the redaction the words are still in %v", held)
				}
				w.Check(t)
			})
		}
	})
}

// TestRedactHeldValue (R167's R165-G2): a value no operation changes, a
// retired template's reason and a removed lint rule's or allow entry's
// rule, pattern and reason, is a redaction target itself. With the words
// a ticket's title holds in each such field, the title's plan offers the
// field as a target and lists the object's events that carry it with the
// field in needs, never in edit_first; the apply of the title, the field
// and the events leaves no column of any table holding the words, the row
// and its events alike, and every check passes. A pattern's hash stays as
// it was. An active rule's field is no target: lint_rule.update or
// lint_rule.remove changes it. Guard redact_held_values.
func TestRedactHeldValue(t *testing.T) {
	type world = *apitest.World
	addRule := func(t *testing.T, w world, rule, pattern, reason string) string {
		var out api.LintRuleAddOut
		w.Lead().Call("lint_rule.add", apitest.P{"ws": apitest.PA}, body{"rule": rule, "kind": "literal", "pattern": pattern,
			"reason": reason}).WantStatus(t, http.StatusCreated).JSON(t, &out)
		return out.Rule.ID
	}
	addAllow := func(t *testing.T, w world, rule, pattern, reason string) string {
		var out api.LintAllowAddOut
		w.Lead().Call("lint_allow.add", apitest.P{"ws": apitest.PA}, body{"rule": rule, "kind": "literal", "pattern": pattern,
			"reason": reason}).WantStatus(t, http.StatusCreated).JSON(t, &out)
		return out.Allow.ID
	}
	remove := func(t *testing.T, w world, op, id, reason string) {
		w.Lead().Call(op, apitest.P{"ws": apitest.PA, "id": id}, body{"expected_version": 1, "reason": reason}).WantStatus(t, http.StatusOK)
	}
	const why = "Since " + otter + " moved."
	cases := []struct {
		name, object, field string
		// place puts the words in the field, once the ticket holds them,
		// and answers the object's id.
		place func(t *testing.T, w world) string
	}{
		{"retired template", "template", "retire_reason", func(t *testing.T, w world) string {
			lead := w.Lead()
			var ed api.TemplateEditOut
			lead.Call("template.edit", apitest.P{"ws": apitest.PA, "key": "release"}, body{"target_kind": "ticket", "target": "task",
				"fields": []any{}, "sections": []any{}, "activate": true}).WantStatus(t, http.StatusOK).JSON(t, &ed)
			lead.Call("template.retire", apitest.P{"ws": apitest.PA, "key": "release"}, body{"expected_version": ed.Template.RowVersion,
				"reason": why}).WantStatus(t, http.StatusOK)
			var id string
			if err := w.Store().R.QueryRowContext(context.Background(), `SELECT t.id FROM template t JOIN workspace ws ON ws.id = t.workspace_id
				WHERE ws.key = ? AND t.key = 'release'`, apitest.PA).Scan(&id); err != nil {
				t.Fatal(err)
			}
			return id
		}},
		{"removed rule's rule", "lint_rule", "rule", func(t *testing.T, w world) string {
			id := addRule(t, w, otter, "cabinet.example.org", "Cabinet hosts stay out of tickets.")
			remove(t, w, "lint_rule.remove", id, "The hosts moved.")
			return id
		}},
		{"removed rule's pattern", "lint_rule", "pattern", func(t *testing.T, w world) string {
			id := addRule(t, w, "cabinet-host", otter, "Cabinet hosts stay out of tickets.")
			remove(t, w, "lint_rule.remove", id, "The hosts moved.")
			return id
		}},
		{"removed rule's reason", "lint_rule", "reason", func(t *testing.T, w world) string {
			id := addRule(t, w, "cabinet-host", "cabinet.example.org", "Cabinet hosts stay out of tickets.")
			remove(t, w, "lint_rule.remove", id, why)
			return id
		}},
		{"removed allow entry's rule", "lint_allow", "rule", func(t *testing.T, w world) string {
			rule := addRule(t, w, otter, "cabinet.example.org", "Cabinet hosts stay out of tickets.")
			id := addAllow(t, w, otter, "cabinet.example.org/ok", "The public cabinet.")
			remove(t, w, "lint_allow.remove", id, "Not public now.")
			remove(t, w, "lint_rule.remove", rule, "The hosts moved.")
			return id
		}},
		{"removed allow entry's pattern", "lint_allow", "pattern", func(t *testing.T, w world) string {
			id := addAllow(t, w, "home-path", otter, "The container's own home.")
			remove(t, w, "lint_allow.remove", id, "Not needed now.")
			return id
		}},
		{"removed allow entry's reason", "lint_allow", "reason", func(t *testing.T, w world) string {
			id := addAllow(t, w, "home-path", "/home/app/", "The container's own home.")
			remove(t, w, "lint_allow.remove", id, why)
			return id
		}},
	}
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				w := apitest.New(t, engine)
				lead := w.Lead()
				var tk api.TicketCreateOut
				lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "h:target", "title": otter}).
					WantStatus(t, http.StatusCreated).JSON(t, &tk)
				id := c.place(t, w)
				hash := func() string {
					if c.object == "template" {
						return ""
					}
					var h string
					if err := w.Store().R.QueryRowContext(context.Background(), "SELECT pattern_hash FROM "+c.object+" WHERE id = ?", id).
						Scan(&h); err != nil {
						t.Fatal(err)
					}
					return h
				}
				before := hash()
				title := body{"object": "ticket", "id": tk.Ticket.Key, "field": "title"}
				var plan api.RedactionPlanOut
				lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": []any{title}}).WantStatus(t, http.StatusOK).JSON(t, &plan)
				targets := []any{title}
				var events []int64
				offered, needed := false, false
				for _, o := range plan.Occurrences {
					t.Logf("occurrence: %s %s %q seq %d needs %+v edit_first %+v", o.Object, o.ID, o.Field, o.Seq, o.Needs, o.EditFirst)
					if len(o.EditFirst) > 0 {
						t.Errorf("event %d holds %+v in edit_first", o.Seq, o.EditFirst)
					}
					if o.Seq != 0 {
						events = append(events, o.Seq)
						for _, n := range o.Needs {
							needed = needed || n.Object == c.object && n.ID == id && n.Field == c.field
						}
						continue
					}
					offered = offered || o.Object == c.object && o.ID == id && o.Field == c.field
					targets = append(targets, body{"object": o.Object, "id": o.ID, "field": o.Field})
				}
				if !offered {
					t.Fatalf("the plan offers no target %s %s's %s", c.object, id, c.field)
				}
				// The pattern is in the events by its hash alone.
				if c.field != "pattern" && !needed {
					t.Errorf("no event needs %s %s's %s", c.object, id, c.field)
				}
				lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": targets, "events": events, "reason": "a cabinet",
					"as_of_seq": plan.AsOfSeq, "idempotency_key": "h:held"}).WantStatus(t, http.StatusCreated)
				if held := tablesHolding(t, w, engine, otter); len(held) > 0 {
					t.Errorf("after the redaction the words are still in %v", held)
				}
				if after := hash(); after != before {
					t.Errorf("the pattern's hash before the redaction %q, after it %q", before, after)
				}
				w.Check(t)
			})
		}
		t.Run("active rule", func(t *testing.T) {
			w := apitest.New(t, engine)
			id := addRule(t, w, "cabinet-host", "cabinet.example.org", why)
			p := w.Lead().Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": []any{body{"object": "lint_rule", "id": id,
				"field": "reason"}}}).WantProblem(t, http.StatusUnprocessableEntity, "invalid_reference")
			if !strings.Contains(p.Fix, "lint_rule.update") || !strings.Contains(p.Fix, "lint_rule.remove") {
				t.Errorf("an active rule's reason as a target: %q %q", p.Detail, p.Fix)
			}
		})
	})
}

// changeConfig changes PA's config through config.change, its labels as
// edit makes them.
func changeConfig(t *testing.T, w *apitest.World, edit func(labels []any) []any) {
	t.Helper()
	lead := w.Lead()
	var cfg api.ConfigGetOut
	lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
	raw, err := json.Marshal(cfg.Config)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	labels, _ := m["labels"].([]any)
	m["labels"] = edit(labels)
	lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": cfg.ConfigVersion, "config": m}).WantStatus(t, http.StatusOK)
}

// memberVersion is a member of PA's membership version.
func memberVersion(t *testing.T, w *apitest.World, handle string) int64 {
	t.Helper()
	var v int64
	if err := w.Store().R.QueryRowContext(context.Background(), `SELECT m.version FROM membership m JOIN actor a ON a.id = m.actor_id
		JOIN workspace ws ON ws.id = m.workspace_id WHERE a.handle = ? AND ws.key = ?`, handle, apitest.PA).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}
