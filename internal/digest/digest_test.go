package digest_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/clock"
	"baton/internal/digest"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// TestDigestClaims (slice 3's ruling 18, DR3-G4; guards digest_claims and
// digest_claims_line): an agent's digest lists, second after the answers,
// the claims it lost in its window, newest first, each with who ended it
// and why, then the live claims its other sessions hold, each with the
// call that resumes it; a resume is not a loss. Its header's claims line
// counts its live claims against its limit, and its role's.
func TestDigestClaims(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		impl := w.Agent("impl-1", "box-a", "implementer")
		var cfg api.ConfigGetOut
		lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
		cfg.Config.Limits = &workflow.Limits{Agents: map[string]int{"impl-1": 4}, Roles: map[string]int{"implementer": 5}}
		lead.Call("config.change", apitest.P{"ws": apitest.PA}, map[string]any{"expected_version": cfg.ConfigVersion, "config": cfg.Config}).
			WantSuccess(t)
		keys := make([]string, 3)
		held := make([]api.ClaimOut, 3)
		for i := range keys {
			var out api.TicketCreateOut
			impl.Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": fmt.Sprintf("PA:claims:%d", i),
				"title": []string{"Export the orders", "Export the refunds", "Export the receipts"}[i], "summary": map[string]any{"goal": "Exports finish."}}).
				WantStatus(t, http.StatusCreated).JSON(t, &out)
			keys[i] = out.Ticket.Key
			impl.Call("claim.take", apitest.P{"key": keys[i]}, map[string]any{"ttl_s": 7200}).WantSuccess(t).JSON(t, &held[i])
		}
		lead.Call("claim.takeover", apitest.P{"key": keys[0]}, map[string]any{"expected_claim_id": held[0].Claim, "expected_claim_version": 1,
			"force": true, "reason": "No progress since noon."}).WantSuccess(t)
		lead.Call("claim.break", apitest.P{"key": keys[1]}, map[string]any{"expected_claim_id": held[1].Claim, "expected_claim_version": 1,
			"reason": "Stalled on the rounding rule."}).WantSuccess(t)

		check := func(who string, d *api.Digest, other string, lease int) {
			t.Helper()
			if d == nil {
				t.Fatalf("%s: no digest", who)
			}
			p := d.Claims
			var tickets, whys []string
			for _, r := range p.Rows {
				tickets, whys = append(tickets, r.Ticket), append(whys, r.Why)
			}
			want := []string{keys[1], keys[0], keys[2]}
			if !slices.Equal(tickets, want) || !slices.Equal(whys, []string{digest.WhyBroken, digest.WhyTakenOver, digest.WhyResume}) ||
				p.Count != 3 || p.Call != digest.CallClaims {
				t.Fatalf("%s: claims %+v; want %v broken, taken over, then held by the other session", who, p, want)
			}
			if r := p.Rows[0].Text; !strings.HasPrefix(r, "lost: "+lead.Handle+" broke your claim at ") || !strings.HasSuffix(r, `, "Stalled on the rounding rule."`) {
				t.Errorf("%s: the break's row reads %q", who, r)
			}
			if r := p.Rows[1].Text; !strings.HasPrefix(r, "lost: "+lead.Handle+" took it over at ") || !strings.HasSuffix(r, `, "No progress since noon."`) {
				t.Errorf("%s: the takeover's row reads %q", who, r)
			}
			if r := p.Rows[2].Text; r != fmt.Sprintf("held by your session %s, lease %d min left", clock.ShortID(other), lease) {
				t.Errorf("%s: the other session's row reads %q", who, r)
			}
			var line *api.DigestClaimsLine
			for i := range d.Header.Claims {
				if d.Header.Claims[i].Workspace == apitest.PA {
					line = &d.Header.Claims[i]
				}
			}
			want1 := api.DigestClaimsLine{Workspace: apitest.PA, Held: 1, Limit: 4, Role: "implementer", RoleHeld: 1, RoleLimit: 5}
			if line == nil || *line != want1 {
				t.Errorf("%s: the header's claims lines %+v; want %+v", who, d.Header.Claims, want1)
			}
		}

		// impl-1's next session, beside its first, which holds keys[2].
		m := impl.Connection()
		var started api.SessionStartOut
		m.Call("session.start", nil, map[string]any{"acting_roles": map[string]string{apitest.PA: "implementer"},
			"install_id": m.InstallID, "host_label": m.HostLabel, "client_version": "1.0.0"}).
			WantStatus(t, http.StatusCreated).JSON(t, &started)
		check("the next session's start", started.Digest, impl.SessionID, 120)

		// The next session resumes keys[2]: the first session's digest lists
		next := m.WithToken(started.SessionToken)
		// it as held by the next one, and not as lost. It sends the command
		// the CLI prints under the row, as it stands.
		r := started.Digest.Claims.Rows[2]
		call, quoted, _ := strings.Cut(api.ResumeCommand(r.Ticket, r.Claim, r.ClaimVersion), " --body ")
		var body map[string]any
		if err := json.Unmarshal([]byte(strings.Trim(quoted, "'")), &body); err != nil || call != "baton call claim.takeover key="+keys[2] {
			t.Fatalf("the command under the row: %q, %v", call, err)
		}
		next.Call("claim.takeover", apitest.P{"key": keys[2]}, body).WantSuccess(t)
		var d api.Digest
		impl.Call("digest.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &d)
		check("the first session's digest.get", &d, started.Session.ID, 15)

		// A session of another connection of impl-1's is told where the claim
		// is, and not to resume it: a resume there is refused.
		apart := w.Agent("impl-1", "box-b", "implementer")
		var there api.Digest
		apart.Call("digest.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &there)
		i := slices.IndexFunc(there.Claims.Rows, func(r api.DigestRow) bool { return r.Ticket == keys[2] })
		if i < 0 || there.Claims.Rows[i].Why != digest.WhyElsewhere || there.Claims.Rows[i].Claim != "" {
			t.Fatalf("the digest on another connection: claims %+v; want %s held %s, with no claim to resume", there.Claims, keys[2], digest.WhyElsewhere)
		}
		r = d.Claims.Rows[2]
		_, quoted, _ = strings.Cut(api.ResumeCommand(r.Ticket, r.Claim, r.ClaimVersion), " --body ")
		if err := json.Unmarshal([]byte(strings.Trim(quoted, "'")), &body); err != nil {
			t.Fatal(err)
		}
		if got := apart.Call("claim.takeover", apitest.P{"key": keys[2]}, body); got.Status < 400 {
			t.Errorf("a resume on another connection: %d; want it refused", got.Status)
		}
	})
}

// TestDigestWindowPerSession (slice 2d plan, section 7 and ruling 6; guard
// digest_window): a session's digest starts its window where the session's
// last digest left off, since= sets it, and another live session of the
// same agent never shares it: its session.start digest starts at 0 while
// no session of the agent has ended.
func TestDigestWindowPerSession(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		impl := w.Agent("impl-1", "box-a", "implementer")
		window := func(d api.Digest) api.DigestWindow {
			t.Helper()
			if len(d.Header.Workspaces) != 1 || d.Header.Workspaces[0].Workspace != apitest.PA {
				t.Fatalf("the digest's windows: %+v; want PA's alone", d.Header.Workspaces)
			}
			return d.Header.Workspaces[0]
		}
		get := func(p apitest.P) api.DigestWindow {
			t.Helper()
			var d api.Digest
			impl.Call("digest.get", p, nil).WantStatus(t, http.StatusOK).JSON(t, &d)
			if d.UsedBytes == 0 || d.UsedBytes > 6144 {
				t.Fatalf("used_bytes %d", d.UsedBytes)
			}
			return window(d)
		}
		// New inserts the session, so its first digest starts at 0. NewReal's
		// session.start answered the session's first digest, so digest.get
		// starts where that one left off: a digest before any change shows
		// where, its window empty.
		var since int64
		if w.Real() {
			start := get(nil)
			if start.Since == 0 || start.Since != start.AsOfSeq {
				t.Fatalf("after session.start's digest, the window: %+v; want since its head, up to the same head", start)
			}
			since = start.AsOfSeq
		}
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": "PA:digest:0", "title": "Refund path"}).
			WantStatus(t, http.StatusCreated)
		first := get(nil)
		if first.Since != since || first.AsOfSeq <= since {
			t.Fatalf("the first digest's window: %+v; want since %d and the workspace's head", first, since)
		}
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": "PA:digest:1", "title": "Receipt total"}).
			WantStatus(t, http.StatusCreated)
		next := get(nil)
		if next.Since != first.AsOfSeq || next.AsOfSeq <= first.AsOfSeq {
			t.Fatalf("the next digest's window: %+v; want since %d, up to a newer head", next, first.AsOfSeq)
		}
		if set := get(apitest.P{"since": apitest.PA + ":1"}); set.Since != 1 || set.AsOfSeq != next.AsOfSeq {
			t.Fatalf("since=PA:1 gives the window %+v", set)
		}
		// A place as next_after gives it, its mark not checked.
		if set := get(apitest.P{"since": apitest.PA + ":1-1a2b3c4d"}); set.Since != 1 || set.AsOfSeq != next.AsOfSeq {
			t.Fatalf("since=PA:1-1a2b3c4d gives the window %+v", set)
		}
		// A since= naming a workspace the session does not act in is left
		// out of the header, so the omission shows; PA keeps the session's
		// own window (R179, CB1-G14).
		if own := get(apitest.P{"since": apitest.PB + ":1"}); own.Since != next.AsOfSeq || own.AsOfSeq != next.AsOfSeq {
			t.Fatalf("since=PB:1 gives PA the window %+v; want since %d", own, next.AsOfSeq)
		}

		m := impl.Connection()
		var out api.SessionStartOut
		m.Call("session.start", nil, map[string]any{"acting_roles": map[string]string{apitest.PA: "implementer"},
			"install_id": m.InstallID, "host_label": m.HostLabel, "client_version": "1.0.0"}).
			WantStatus(t, http.StatusCreated).JSON(t, &out)
		if out.DigestOmitted || out.Digest == nil {
			t.Fatalf("session.start answered digest_omitted %v", out.DigestOmitted)
		}
		if other := window(*out.Digest); other.Since != 0 || other.AsOfSeq != next.AsOfSeq {
			t.Fatalf("another live session's window: %+v; want since 0, up to %d", other, next.AsOfSeq)
		}
	})
}

// TestDigestLeavesWorkspacesLeft (R191): once member.remove takes an agent
// out of a workspace its live session acts in, the session's digest, its
// ready and Not moved lists there and the snapshot of a ticket there show
// nothing of that workspace, as ticket.get there answers 404. The reads
// check membership as it is now: member.remove writes no identity table,
// so the session's acting roles still name the workspace.
func TestDigestLeavesWorkspacesLeft(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		impl := w.Agent("impl-1", "box-a", "implementer", apitest.OnWorkspaces(apitest.PA, apitest.PB))
		var out api.TicketCreateOut
		lead.Call("ticket.create", apitest.P{"ws": apitest.PB}, map[string]any{"idempotency_key": "PB:left:0", "title": "Supplier terms",
			"assignees": []string{"impl-1"}, "summary": map[string]any{"goal": "Agree the terms."}}).WantStatus(t, http.StatusCreated).JSON(t, &out)
		lead.Call("ticket.transition", apitest.P{"key": out.Ticket.Key}, map[string]any{"expected_version": out.Ticket.Version, "to": "ready"}).
			WantStatus(t, http.StatusOK)
		list := func(ws, which string) *apitest.Response {
			return impl.Call("ticket.list", apitest.P{"ws": ws, which: "me"}, nil)
		}
		// While a member, the ticket is ready for impl-1 and its snapshot reads.
		var rl api.TicketListOut
		list(apitest.PB, "ready_for").WantStatus(t, http.StatusOK).JSON(t, &rl)
		if rl.Total != 1 || rl.Tickets[0].Key != out.Ticket.Key {
			t.Fatalf("PB's ready list before the removal: %+v; want %s", rl.Tickets, out.Ticket.Key)
		}
		impl.Call("snapshot.get", apitest.P{"key": out.Ticket.Key}, nil).WantStatus(t, http.StatusOK)
		// A question to it there waits on it only while it can read it.
		lead.Call("entry.append", apitest.P{"key": out.Ticket.Key}, map[string]any{"idempotency_key": "PB:left:q", "type": "question",
			"body": "Are the terms agreed?", "fields": map[string]any{"addressee": "impl-1"}}).WantStatus(t, http.StatusCreated)
		var while api.Digest
		impl.Call("digest.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &while)
		if while.Owed.Count != 1 || while.Owed.Rows[0].Ticket != out.Ticket.Key {
			t.Fatalf("the digest while a member of PB owes %+v; want the question on %s", while.Owed, out.Ticket.Key)
		}
		var ml api.MemberListOut
		lead.Call("member.list", apitest.P{"ws": apitest.PB}, nil).WantStatus(t, http.StatusOK).JSON(t, &ml)
		for _, m := range ml.Members {
			if m.Handle == "impl-1" {
				lead.Call("member.remove", apitest.P{"ws": apitest.PB, "handle": "impl-1"}, map[string]any{"expected_version": m.Version}).
					WantStatus(t, http.StatusOK)
			}
		}
		impl.Call("ticket.get", apitest.P{"key": out.Ticket.Key}, nil).WantStatus(t, http.StatusNotFound)
		var d api.Digest
		impl.Call("digest.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &d)
		if len(d.Header.Workspaces) != 1 || d.Header.Workspaces[0].Workspace != apitest.PA || d.ReadyForMe.Count != 0 || d.Owed.Count != 0 {
			t.Fatalf("the digest after leaving PB: windows %+v, ready %+v, owed %+v; want PA's window alone and no rows", d.Header.Workspaces, d.ReadyForMe,
				d.Owed)
		}
		list(apitest.PB, "ready_for").WantStatus(t, http.StatusNotFound)
		list(apitest.PB, "behind").WantStatus(t, http.StatusNotFound)
		impl.Call("snapshot.get", apitest.P{"key": out.Ticket.Key}, nil).WantStatus(t, http.StatusNotFound)
		// PA, where impl-1 is still a member, answers as before.
		list(apitest.PA, "ready_for").WantStatus(t, http.StatusOK)
		// Read side only: the session still names PB.
		var sg struct {
			Session struct {
				ActingRoles map[string]string `json:"acting_roles"`
			} `json:"session"`
		}
		impl.Call("session.get", apitest.P{"id": impl.SessionID}, nil).WantStatus(t, http.StatusOK).JSON(t, &sg)
		if sg.Session.ActingRoles[apitest.PB] == "" {
			t.Fatalf("the session's acting roles after the removal: %v; want PB still named", sg.Session.ActingRoles)
		}
	})
}

// TestOrphanedItems (O11 F5; guard items_orphaned): an open item whose
// owner holds no claim on a ticket someone else holds reads "held by" the
// holder in its owner's digest, through digest.get and session.start's
// digest, after "role X" for an item a role owns. An item the holder owns
// by its acting role is not orphaned, nor is any item while its owner
// holds the ticket or nobody does.
func TestOrphanedItems(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		impl := w.Agent("impl-1", "box-a", "implementer")
		other := w.Agent("impl-2", "box-b", "implementer")
		var out api.TicketCreateOut
		impl.Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": "PA:orphan:0", "title": "Refund path",
			"summary": map[string]any{"goal": "Refunds follow the decided rule."}}).WantStatus(t, http.StatusCreated).JSON(t, &out)
		key := out.Ticket.Key
		take := func(c *apitest.Client) {
			t.Helper()
			c.Call("claim.take", apitest.P{"key": key}, map[string]any{"ttl_s": 7200}).WantSuccess(t)
		}
		release := func(c *apitest.Client) {
			t.Helper()
			c.Call("claim.release", apitest.P{"key": key}, map[string]any{}).WantSuccess(t)
		}
		whys := func(d *api.Digest) []string {
			t.Helper()
			var got []string
			for _, r := range d.MyOpenItems.Rows {
				if r.Ticket != key {
					t.Fatalf("my_open_items: %+v; want rows on %s alone", d.MyOpenItems.Rows, key)
				}
				got = append(got, r.Why)
			}
			return got
		}
		want := func(when string, w ...string) {
			t.Helper()
			var d api.Digest
			impl.Call("digest.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &d)
			if got := whys(&d); !slices.Equal(got, w) {
				t.Fatalf("%s: my_open_items' why is %q; want %q", when, got, w)
			}
		}

		take(impl)
		for i, owner := range []string{"impl-1", "role:implementer"} {
			impl.Call("item.add", apitest.P{"key": key}, map[string]any{"idempotency_key": fmt.Sprintf("PA:orphan:item:%d", i),
				"text": fmt.Sprintf("Note refund path %d", i), "owner": owner}).WantStatus(t, http.StatusCreated)
		}
		want("while impl-1 holds it", "", "role implementer")
		release(impl)
		want("while nobody holds it", "", "role implementer")

		take(lead)
		want("while lead holds it", "held by lead", "role implementer, held by lead")
		m := impl.Connection()
		var started api.SessionStartOut
		m.Call("session.start", nil, map[string]any{"acting_roles": map[string]string{apitest.PA: "implementer"},
			"install_id": m.InstallID, "host_label": m.HostLabel, "client_version": "1.0.0"}).
			WantStatus(t, http.StatusCreated).JSON(t, &started)
		if started.Digest == nil {
			t.Fatal("session.start answered no digest")
		}
		if got := whys(started.Digest); !slices.Equal(got, []string{"held by lead", "role implementer, held by lead"}) {
			t.Fatalf("session.start's digest: my_open_items' why is %q; want them held by lead", got)
		}
		release(lead)

		// impl-1's first session holds it; the digest of its second, live
		// beside it, marks nothing.
		take(impl)
		var again api.SessionStartOut
		m.Call("session.start", nil, map[string]any{"acting_roles": map[string]string{apitest.PA: "implementer"},
			"install_id": m.InstallID, "host_label": m.HostLabel, "client_version": "1.0.0"}).
			WantStatus(t, http.StatusCreated).JSON(t, &again)
		var renewed api.ClaimRenewOut
		impl.Call("claim.renew", nil, map[string]any{"tickets": []string{key}}).WantSuccess(t).JSON(t, &renewed)
		if len(renewed.Failed) != 0 || again.Digest == nil {
			t.Fatalf("the first session's renewal: %+v; the second session's digest: %v", renewed.Failed, again.Digest)
		}
		if got := whys(again.Digest); !slices.Equal(got, []string{"", "role implementer"}) {
			t.Fatalf("impl-1's other session's digest: my_open_items' why is %q; want no holder named", got)
		}
		release(impl)

		take(other)
		want("while impl-2 holds it as implementer", "held by impl-2", "role implementer")
	})
}

// TestDigestOwesQuestions (BAT-228; guard digest_questions): an agent's
// digest lists under owed, first, each open question it answers, as
// needs.get's Answer lists them: one to its handle and one to a role it
// holds, each once, with its entry, the call that reads it, who asked and
// when, and why ("answer", naming the role), and says once how to answer
// one; a question to a role it does not hold is
// not listed; and a question to its role whose body mentions it is not
// listed again under mentions.
func TestDigestOwesQuestions(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		coord := w.Agent("coord-1", "box-c", "coordinator")
		w.Agent("impl-1", "box-a", "implementer")
		var out api.TicketCreateOut
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": "PA:owes:0", "title": "Assign the export",
			"summary": map[string]any{"goal": "The export has an owner."}}).WantStatus(t, http.StatusCreated).JSON(t, &out)
		key := out.Ticket.Key
		ask := func(n int, to, body string) string {
			t.Helper()
			var e api.EntryAppendOut
			lead.Call("entry.append", apitest.P{"key": key}, map[string]any{"idempotency_key": fmt.Sprintf("PA:owes:q%d", n), "type": "question",
				"body": body, "fields": map[string]any{"addressee": to}}).WantStatus(t, http.StatusCreated).JSON(t, &e)
			return e.Entry.ID
		}
		toRole := ask(1, "role:coordinator", "Who should take this ticket? @coord-1, assign it to the agent that fits.")
		toMe := ask(2, "coord-1", "Is the export's owner on leave this week?")
		ask(3, "role:implementer", "Who has room for the export this week?")

		var d api.Digest
		coord.Call("digest.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &d)
		var got []string
		for _, r := range d.Owed.Rows {
			got = append(got, fmt.Sprintf("%s %s %s %s %q", r.Ticket, r.Entry, r.Read, r.Why, strings.SplitN(r.Text, ": ", 2)[0]))
		}
		by := "lead, " + time.UnixMilli(w.Clock.NowMs()).UTC().Format("15:04")
		want := []string{fmt.Sprintf("%s %s entry.get answer, role coordinator %q", key, toRole, by),
			fmt.Sprintf("%s %s entry.get answer %q", key, toMe, by)}
		if !slices.Equal(got, want) || d.Owed.Count != 2 || d.Owed.Call != digest.CallOwed || d.AnswerWith != digest.AnswerWith {
			t.Fatalf("owed: %d rows %q, call %s, answered with %q; want 2, %q, %s, %q", d.Owed.Count, got, d.Owed.Call, d.AnswerWith, want,
				digest.CallOwed, digest.AnswerWith)
		}
		for _, r := range d.Mentions.Rows {
			if r.Entry == toRole {
				t.Fatalf("mentions lists %s, which owed lists: %+v", toRole, d.Mentions.Rows)
			}
		}
	})
}

// TestDigestQuestionsFirst (BAT-228; guard digest_questions): an agent's owed part lists its open
// questions ahead of every other row, across its workspaces: a question in
// PB comes before PartRows waits in PA, so a client that cuts the rows
// still sees it (the CLI's headline then counts questions and waits, as
// the CLI's TestDigestTextQuestions reads).
func TestDigestQuestionsFirst(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		coord := w.Agent("coord-1", "box-c", "coordinator", apitest.OnWorkspaces(apitest.PA, apitest.PB))
		create := func(ws, n string) string {
			t.Helper()
			var out api.TicketCreateOut
			lead.Call("ticket.create", apitest.P{"ws": ws}, map[string]any{"idempotency_key": ws + ":first:" + n, "title": "Export " + n,
				"summary": map[string]any{"goal": "The export runs."}}).WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out.Ticket.Key
		}
		for i := range digest.PartRows {
			key := create(apitest.PA, fmt.Sprint(i))
			lead.Call("wait.add", apitest.P{"key": key}, map[string]any{"idempotency_key": key + ":wait", "kind": "actor", "target": "coord-1",
				"reason": "Needed before the move."}).WantStatus(t, http.StatusCreated)
		}
		key := create(apitest.PB, "q")
		var e api.EntryAppendOut
		lead.Call("entry.append", apitest.P{"key": key}, map[string]any{"idempotency_key": key + ":q", "type": "question",
			"body": "Is the export's owner on leave this week?", "fields": map[string]any{"addressee": "coord-1"}}).WantStatus(t, http.StatusCreated).JSON(t, &e)

		var d api.Digest
		coord.Call("digest.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &d)
		if d.Owed.Count != digest.PartRows+1 || len(d.Owed.Rows) == 0 || d.Owed.Rows[0].Entry != e.Entry.ID {
			t.Fatalf("owed: %d of %d rows %+v; want %s first", len(d.Owed.Rows), d.Owed.Count, d.Owed.Rows, e.Entry.ID)
		}
	})
}

// TestDigestCoordinators (design section 3, Notifications): the digest
// counts the acts coordinators did for people today in one line per
// workspace, and says nothing while none did any.
func TestDigestCoordinators(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		lc := w.Agent("lead-coord", "box-c", "planner", apitest.WithScopes("read", "write", "decide"))
		impl := w.Agent("impl-1", "box-a", "implementer", apitest.WithScopes("read", "write", "decide"))
		w.Human("pat", apitest.Member, apitest.PA)
		var cfg api.ConfigGetOut
		lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
		cfg.Config.Coordinators = &workflow.Coordinators{Agents: []string{"lead-coord"}}
		lead.Call("config.change", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": "PA:coord", "expected_version": cfg.ConfigVersion,
			"config": cfg.Config}).WantStatus(t, http.StatusOK)
		var d api.Digest
		impl.Call("digest.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &d)
		if d.Coordinators != "" {
			t.Fatalf("before any act, the digest's coordinators line is %q, want none", d.Coordinators)
		}
		var raised api.DecisionRaiseOut
		impl.Call("decision.raise", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": "PA:raise", "kind": "technical", "addressee": "pat",
			"question": "With a discount code and a gift card, which applies first?",
			"options": []any{map[string]any{"key": "A", "label": "Discount first", "explanation": "Code, then gift card.", "trade_off": "Matches the terms"},
				map[string]any{"key": "B", "label": "Gift card first", "explanation": "Gift card, then code.", "trade_off": "Simpler"}},
			"recommendation": map[string]any{"option": "A", "reason": "Matches the terms."}}).WantStatus(t, http.StatusCreated).JSON(t, &raised)
		lc.Call("decision.answer", apitest.P{"key": raised.Decision.Key}, map[string]any{"expected_version": raised.Decision.Version, "kind": "option",
			"option": "A", "idempotency_key": "PA:answer"}).WantStatus(t, http.StatusCreated)
		impl.Call("digest.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &d)
		if want := "coordinators acted for people today: " + apitest.PA + " 1"; d.Coordinators != want {
			t.Fatalf("the digest's coordinators line is %q, want %q", d.Coordinators, want)
		}
	})
}
