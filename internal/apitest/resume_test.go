package apitest_test

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/testenv"
)

type obj = map[string]any

// resumeFill makes the scenario's text: what it must say, alone, or at
// limits filled to its limit in a three-byte script.
type resumeFill struct{ limits bool }

// text is say filled to n characters.
func (f resumeFill) text(say string, n int) string {
	if !f.limits {
		return say
	}
	return say + strings.Repeat("漢", n-utf8.RuneCountInString(say))
}

// bytes is say filled to n bytes of UTF-8.
func (f resumeFill) bytes(say string, n int) string {
	if !f.limits {
		return say
	}
	k := n - len(say)
	return say + strings.Repeat("漢", k/3) + strings.Repeat("x", k%3)
}

// resumer is the next session's client, limited to session.start,
// digest.get, snapshot.get and writes: any other call fails the test.
type resumer struct {
	t    *testing.T
	w    *apitest.World
	c    *apitest.Client
	tag  string
	keys int
}

func (r *resumer) call(op string, p apitest.P, q url.Values, b any) *apitest.Response {
	r.t.Helper()
	spec, ok := r.w.Registry().Spec(op)
	if !ok || spec.Scope != registry.Write && op != "session.start" && op != "digest.get" && op != "snapshot.get" && op != "claim.take" {
		r.t.Fatalf("the resuming client may not call %s", op)
	}
	if m, ok := b.(obj); ok && spec.Key != registry.KeyNone {
		r.keys++
		m["idempotency_key"] = fmt.Sprintf("resume:%s:%s:%d", r.tag, op, r.keys)
	}
	return r.c.CallQuery(op, p, q, b)
}

// startSession starts a session on m's connection acting as implementer in
// PA, and returns its answer and the session's client.
func startSession(t *testing.T, m *apitest.Client) (api.SessionStartOut, *apitest.Client) {
	t.Helper()
	var out api.SessionStartOut
	m.Call("session.start", nil, obj{"acting_roles": obj{apitest.PA: "implementer"}, "install_id": m.InstallID,
		"host_label": m.HostLabel, "client_version": apitest.ClientVersion}).WantStatus(t, http.StatusCreated).JSON(t, &out)
	return out, m.WithToken(out.SessionToken)
}

// endSession ends the session of c, whose id is id.
func endSession(t *testing.T, c *apitest.Client, id string) {
	t.Helper()
	c.Call("session.end", apitest.P{"id": id}, obj{}).WantStatus(t, http.StatusOK)
}

// digestRow reports whether part has a row matching match.
func digestRow(part api.DigestPart, match func(api.DigestRow) bool) *api.DigestRow {
	for i := range part.Rows {
		if match(part.Rows[i]) {
			return &part.Rows[i]
		}
	}
	return nil
}

// TestResumeAfterSessionEnds (slice 2d plan, section 7; R179, CB1-G15;
// guards snapshot_handoff, snapshot_versions, digest_ready): impl-1 on
// box-a builds a ticket in progress with a decision in force, an item, a
// finding and an external wait, sends handoff.write and ends its session.
// The next session, on box-b and in an impl-2 variant on box-c, uses a
// client limited to session.start, digest.get, snapshot.get and writes,
// which reads every id, key and version from the digest or the snapshot.
// While the wait is open the ticket is not ready (R179): the session-start
// digest lists the item under my_open_items and, for impl-1, lead's answer
// under answered. Once pat, a person, closes the wait (B3I-G3), digest.get
// lists the ticket under ready_for_me with why. The client ticks the item
// with item.settle, edits the summary citing the decision the snapshot
// holds, and makes the move the hand-off names, at the version of a
// snapshot read after its own writes (B3I-G2), with the fields its
// next_transitions names, each the first time. The impl-1 case runs again
// at 2,000 entries with every field the scenario writes at its limit.
func TestResumeAfterSessionEnds(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead, pat := w.Lead(), w.Human("pat", apitest.Member, apitest.PA)
		boxA, boxB, boxC := w.Agent("impl-1", "box-a", "implementer"), w.Agent("impl-1", "box-b", "implementer"),
			w.Agent("impl-2", "box-c", "implementer")
		for _, c := range []*apitest.Client{boxA, boxB, boxC} {
			endSession(t, c, c.SessionID)
		}
		for i, v := range []struct {
			name    string
			next    *apitest.Client
			owner   string
			fill    resumeFill
			entries int
		}{
			{"impl-1 on box-b", boxB.Connection(), "impl-1", resumeFill{}, 0},
			{"impl-2 on box-c", boxC.Connection(), "role:implementer", resumeFill{}, 0},
			{"impl-1 at the limits", boxB.Connection(), "impl-1", resumeFill{limits: true}, 2000},
		} {
			t.Run(v.name, func(t *testing.T) {
				f, tag := v.fill, strings.ReplaceAll(v.name, " ", "-")
				// impl-1 on box-a builds the ticket and hands it off.
				startA, a := startSession(t, boxA.Connection())
				var created api.TicketCreateOut
				a.Call("ticket.create", apitest.P{"ws": apitest.PA}, obj{"idempotency_key": "resume:create:" + tag,
					"title": f.text(apitest.Title(2*i), 200), "assignees": []string{"impl-1"},
					"summary": obj{"goal": f.text(apitest.Title(2*i+1), 300), "status": f.text("Not started.", 600),
						"next_step": f.text("Find the order.", 300), "notes": f.text("Receipts list the discount first.", 2000)}}).
					WantStatus(t, http.StatusCreated).JSON(t, &created)
				key := created.Ticket.Key
				for _, to := range []string{"ready", "in-progress"} {
					var cur api.TicketGetOut
					lead.Call("ticket.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &cur)
					a.ClaimFirst(t, key, to)
					a.Call("ticket.transition", apitest.P{"key": key}, obj{"expected_version": cur.Ticket.Version, "to": to}).
						WantStatus(t, http.StatusOK)
				}
				options := []any{}
				for i := 0; i < map[bool]int{false: 2, true: 6}[f.limits]; i++ {
					k := string(rune('A' + i))
					if f.limits {
						k = fmt.Sprintf("OPTION%02d", i)
					}
					options = append(options, obj{"key": k, "label": f.text("Option "+k, 80), "explanation": f.text("What "+k+" means.", 300),
						"trade_off": f.text("What "+k+" costs.", 200)})
				}
				first := options[0].(obj)["key"].(string)
				var raised api.DecisionRaiseOut
				a.Call("decision.raise", apitest.P{"ws": apitest.PA}, obj{"idempotency_key": "resume:raise:" + tag, "kind": "technical",
					"question": f.text("Apply the discount before the gift card, or after?", 300), "options": options,
					"recommendation": obj{"option": first, "reason": f.text("Matches the receipt.", 300)}, "addressee": "lead",
					"fields": obj{"blocks": []string{key}, "context": f.bytes("The receipt shows the discount first.", 4096)}}).
					WantStatus(t, http.StatusCreated).JSON(t, &raised)
				dkey := raised.Decision.Key
				answer := "Discount first, then the gift card."
				var d api.DecisionGetOut
				lead.Call("decision.get", apitest.P{"key": dkey}, nil).WantStatus(t, http.StatusOK).JSON(t, &d)
				lead.Call("decision.answer", apitest.P{"key": dkey}, obj{"idempotency_key": "resume:answer:" + tag,
					"expected_version": d.Decision.Version, "kind": "option", "option": first, "comment": f.bytes(answer, 4096)}).
					WantStatus(t, http.StatusCreated)
				var item api.ItemAddOut
				a.Call("item.add", apitest.P{"key": key}, obj{"idempotency_key": "resume:item:" + tag,
					"text": f.text("The receipt lists the discount before the gift card", 200), "owner": v.owner,
					"done_when": f.text("A receipt shows it.", 200)}).WantStatus(t, http.StatusCreated).JSON(t, &item)
				a.Call("entry.append", apitest.P{"key": key}, obj{"idempotency_key": "resume:finding:" + tag, "type": "finding",
					"fields": obj{"severity": "minor"}, "body": f.bytes("The receipt's rounding is off by a cent.", 16384)}).
					WantStatus(t, http.StatusCreated)
				var wait api.WaitAddOut
				a.Call("wait.add", apitest.P{"key": key}, obj{"idempotency_key": "resume:wait:" + tag, "kind": "external",
					"condition": obj{"ref": f.text("9c41e7a", 120), "event": f.text("run.completed", 40), "status": f.text("success", 40)},
					"reason":    f.text("CI on the fix.", 200)}).WantStatus(t, http.StatusCreated).JSON(t, &wait)
				if v.entries > 0 {
					var list api.EntryListOut
					a.CallQuery("entry.list", apitest.P{"key": key}, url.Values{"state": {"all"}, "limit": {"1"}}, nil).
						WantStatus(t, http.StatusOK).JSON(t, &list)
					start := time.Now()
					for i := list.Total; i < v.entries-1; i++ {
						a.Call("entry.append", apitest.P{"key": key}, obj{"idempotency_key": fmt.Sprintf("resume:note:%d", i), "type": "note",
							"body": f.bytes(fmt.Sprintf("Note %d.", i), 16384)}).WantStatus(t, http.StatusCreated)
					}
					t.Logf("%d notes of 16,384 bytes in %v", v.entries-1-list.Total, time.Since(start))
				}
				var sum api.SummaryGetOut
				lead.Call("summary.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &sum)
				work := obj{"branch": "fix/checkout-total", "head": "9c41e7a", "paths": []string{"checkout/total.go"}}
				if f.limits {
					var paths []string
					for i := 0; i < 10; i++ {
						paths = append(paths, fmt.Sprintf("p%d/%s", i, strings.Repeat("q", 8)))
					}
					work = obj{"branch": "fix/" + strings.Repeat("b", 146), "head": strings.Repeat("9", 40), "paths": paths}
				}
				handoff := obj{"idempotency_key": "resume:handoff:" + tag,
					"stopped_at": f.text("Discount applied before the gift card at 9c41e7a; CI is running.", 400),
					"next": []string{f.text("Wait for CI on the fix", 150), f.text("Tick the receipt item", 150),
						f.text("Cite the decision in the summary", 150), f.text("Move to in-review", 150)},
					"work":    work,
					"summary": obj{"expected_version": sum.Summary.Version, "status": f.text("Discount first; CI is running.", 600)}}
				if f.limits {
					handoff["body"] = f.bytes("Where the work is.", 16384)
				}
				a.Call("handoff.write", apitest.P{"key": key}, handoff).WantStatus(t, http.StatusCreated)
				endSession(t, a, startA.Session.ID)

				// The next session: its digest while the wait is open.
				r := &resumer{t: t, w: w, tag: tag}
				var started api.SessionStartOut
				started, r.c = startSession(t, v.next)
				dg := started.Digest
				if started.DigestOmitted || dg == nil {
					t.Fatalf("session.start's digest is omitted")
				}
				if digestRow(dg.MyOpenItems, func(x api.DigestRow) bool { return x.Item == item.Item.ID }) == nil {
					t.Errorf("my_open_items lacks %s: %+v", item.Item.ID, dg.MyOpenItems)
				}
				if v.owner == "impl-1" && digestRow(dg.Answers.Answered, func(x api.DigestRow) bool { return x.Decision == dkey }) == nil {
					t.Errorf("answered lacks lead's answer to %s: %+v", dkey, dg.Answers.Answered)
				}
				if digestRow(dg.ReadyForMe, func(x api.DigestRow) bool { return x.Ticket == key }) != nil {
					t.Errorf("%s is ready while its external wait is open: %+v", key, dg.ReadyForMe)
				}

				// pat, a person, closes the wait; the ticket is then ready.
				var wv api.WaitGetOut
				pat.Call("wait.get", apitest.P{"key": key, "id": wait.Wait.ID}, nil).WantStatus(t, http.StatusOK).JSON(t, &wv)
				pat.Call("wait.close", apitest.P{"key": key, "id": wait.Wait.ID}, obj{"expected_version": wv.Wait.Version, "reason": "CI passed."}).
					WantStatus(t, http.StatusOK)
				var dg2 api.Digest
				r.call("digest.get", nil, nil, nil).WantStatus(t, http.StatusOK).JSON(t, &dg2)
				if row := digestRow(dg2.ReadyForMe, func(x api.DigestRow) bool { return x.Ticket == key }); row == nil || row.Why == "" {
					t.Errorf("ready_for_me lacks %s with why: %+v", key, dg2.ReadyForMe)
				}

				// The snapshot alone: the hand-off, the answer, the item.
				snapshot := func() api.Snapshot {
					var s api.Snapshot
					r.call("snapshot.get", apitest.P{"key": key}, nil, nil).WantStatus(t, http.StatusOK).JSON(t, &s)
					return s
				}
				s := snapshot()
				size := s.UsedBytes
				if s.Handoff == nil {
					t.Fatalf("the snapshot holds no hand-off")
				}
				if s.Activity.Total < v.entries {
					t.Errorf("the snapshot counts %d entries; want %d", s.Activity.Total, v.entries)
				}
				cited := ""
				if s.Decisions != nil {
					for _, b := range s.Decisions.Decisions {
						if b.Answer != nil && b.Answer.Option == first && strings.HasPrefix(b.Answer.Comment, answer) {
							cited = b.Key
						}
					}
				}
				if cited == "" {
					t.Fatalf("the snapshot lacks lead's answer: %+v", s.Decisions)
				}
				ticked := ""
				if s.Items != nil {
					for _, it := range s.Items.Items {
						if strings.HasPrefix(it.Text, "The receipt lists") {
							ticked = it.ID
						}
					}
				}
				if ticked == "" {
					t.Fatalf("the snapshot lacks the item: %+v (omitted %v)", s.Items, s.Omitted)
				}
				// The session before ended, so its claim did: this one claims first.
				r.call("claim.take", apitest.P{"key": key}, nil, obj{}).WantSuccess(t)
				r.call("item.settle", apitest.P{"key": key}, nil, obj{"items": []any{obj{"id": ticked, "to": "done"}}}).WantStatus(t, http.StatusOK)
				r.call("summary.update", apitest.P{"key": key}, nil, obj{"expected_version": s.Summary.Version,
					"status": f.text("Discount first, as "+cited+" decided; CI passed.", 600), "next_step": f.text("Review.", 300)}).
					WantStatus(t, http.StatusOK)

				// The move the hand-off names, from a snapshot read after
				// the client's own writes, with the fields it names.
				s = snapshot()
				var named []int
				for i, tg := range s.NextTransitions {
					if slices.ContainsFunc(s.Handoff.Next, func(n string) bool { return strings.Contains(n, tg.To) }) {
						named = append(named, i)
					}
				}
				if len(named) != 1 {
					t.Fatalf("the hand-off names %d of the moves %+v", len(named), s.NextTransitions)
				}
				tg := s.NextTransitions[named[0]]
				values := obj{"head_revision": "9c41e7a", "verification": []any{obj{"check": "unit tests", "result": "pass", "evidence": "run 12"}}}
				fields := obj{}
				for _, n := range tg.Needs {
					name, ok := strings.CutPrefix(n, "fields.")
					if !ok || values[name] == nil {
						t.Fatalf("the move to %s still needs %s: %+v", tg.To, n, tg.Needs)
					}
					fields[name] = values[name]
				}
				if len(fields) == 0 {
					t.Fatalf("the move to %s names no field", tg.To)
				}
				r.call("ticket.transition", apitest.P{"key": key}, nil, obj{"expected_version": s.Ticket.Version, "to": tg.To, "fields": fields}).
					WantStatus(t, http.StatusOK)

				var after api.TicketGetOut
				lead.Call("ticket.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &after)
				lead.Call("summary.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &sum)
				if after.Ticket.State != "in-review" || !strings.Contains(sum.Summary.Status, cited) {
					t.Errorf("%s is %s with status %.80q; want in-review citing %s", key, after.Ticket.State, sum.Summary.Status, cited)
				}
				t.Logf("%s: snapshots of %d and %d bytes; resumed to %s citing %s", key, size, s.UsedBytes, tg.To, cited)
				endSession(t, r.c, started.Session.ID)
			})
		}
		w.Check(t)
	})
}
