package proposal_test

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// arc creates an arc in Idea as the lead and returns its key.
func (w *world) arc(title string) string {
	w.t.Helper()
	var out api.TicketCreateOut
	w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("arc"), "type": "arc", "title": title}).
		WantStatus(w.t, http.StatusCreated).JSON(w.t, &out)
	return out.Ticket.Key
}

// state is the ticket's state and version.
func (w *world) state(key string) (string, int64) {
	w.t.Helper()
	var got api.TicketGetOut
	w.lead.Call("ticket.get", apitest.P{"key": key}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &got)
	return got.Ticket.State, got.Ticket.Version
}

// TestArcsMoveProposal (BAT-231, BAT-D32; guards arcs_move_skip,
// arcs_move_skip_listed, arcs_move_each and arcs_move_arcs_only): an
// agent with propose, refused a person's moves, proposes four arcs' moves
// in one proposal; proposal.create refuses a ticket that is not an arc, a
// body holding skip and an arc named twice. The proposal lists each move
// with its arc's title and states. An agent at edit and approve may not
// approve it (a person's, as each move is); the lead approves with one
// move unticked in skip, after another arc has moved since: the unticked
// arc stays in Idea, the moved one is named refused with its version
// conflict, and the other two apply in one command. A skip naming no move,
// or every move, and an approval whose moves differ, are refused.
func TestArcsMoveProposal(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		a, b, c, d := w.arc("Checkout redesign"), w.arc("Seats for four"), w.arc("Gift cards"), w.arc("Old games")
		var tk api.TicketCreateOut
		w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("t"), "title": "Login fails on Safari"}).
			WantStatus(t, http.StatusCreated).JSON(t, &tk)
		shape := func(key string) body { return body{"key": key, "to": "to-shape", "expected_version": 1} }

		p := w.propose(w.coord, apitest.PA, "arcs.move", nil, body{"moves": []body{shape(a), shape(tk.Ticket.Key)}}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNotProposable)
		if p.Field != "body.moves[1].key" {
			t.Errorf("a ticket that is not an arc: field %q", p.Field)
		}
		w.propose(w.coord, apitest.PA, "arcs.move", nil, body{"moves": []body{shape(a), shape(b)}, "skip": []string{b}}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNotProposable)
		w.propose(w.coord, apitest.PA, "arcs.move", nil, body{"moves": []body{shape(a), shape(a)}}).
			WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)

		drop := body{"key": d, "to": "dropped", "expected_version": 1, "reason": "Nobody plays them."}
		key := w.proposed(w.coord, apitest.PA, "arcs.move", nil, body{"moves": []body{shape(a), shape(b), shape(c), drop}})
		v := w.get(w.lead, key)
		if v.What != "Move 4 projects: "+a+" to To shape, "+b+" to To shape, "+c+" to To shape and 1 more" {
			t.Errorf("what: %q", v.What)
		}
		if len(v.Arcs) != 4 || v.Arcs[1] != (api.ProposalArc{Key: b, Title: "Seats for four", From: "Idea", To: "To shape"}) || v.Arcs[3].To != "Dropped" {
			t.Errorf("arcs: %+v", v.Arcs)
		}
		if !v.MayApprove {
			t.Errorf("the lead may not approve %s", key)
		}

		// c moves on since: its move alone is a version conflict.
		w.lead.Call("ticket.update", apitest.P{"key": c}, body{"idempotency_key": w.key("u"), "expected_version": 1, "title": "Gift cards for teams"}).
			WantStatus(t, http.StatusOK)
		if v := w.get(w.lead, key); !v.Arcs[2].Moved || v.Arcs[2].From != "" || v.Stale {
			t.Errorf("after %s moved: arcs[2] %+v, stale %v", c, v.Arcs[2], v.Stale)
		}

		agent := w.Agent("arcs-1", "box-z", "coordinator", apitest.WithScopes("read", "write", "arcs_approve"))
		agent.Call("arcs.move", w.params(key), w.approval(key)).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)

		with := func(skip ...string) body {
			ap := w.approval(key)
			ap["skip"] = skip
			return ap
		}
		// A person below the arcs permission's edit level makes none of the
		// moves, so approving is refused whole and the proposal stays pending.
		w.Human("dev", apitest.Member, apitest.PA).Call("arcs.move", w.params(key), with(a)).
			WantProblem(t, http.StatusForbidden, problem.CodeArcsPermissionRequired)
		w.lead.Call("arcs.move", w.params(key), with("PA-999")).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
		w.lead.Call("arcs.move", w.params(key), with(a, b, c, d)).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
		fewer := w.approval(key)
		fewer["moves"] = []body{shape(b), shape(c), drop}
		w.lead.Call("arcs.move", w.params(key), fewer).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeProposalMismatch)

		var out api.ArcsMoveOut
		w.lead.Call("arcs.move", w.params(key), with(a)).WantStatus(t, http.StatusOK).JSON(t, &out)
		if len(out.Moved) != 2 || out.Moved[0].Key != b || out.Moved[0].State != "to-shape" || out.Moved[1].Key != d || out.Moved[1].State != "dropped" {
			t.Errorf("moved: %+v", out.Moved)
		}
		if len(out.Refused) != 1 || out.Refused[0].Key != c || out.Refused[0].Code != problem.CodeVersionConflict {
			t.Errorf("refused: %+v", out.Refused)
		}
		if !slices.Equal(out.Skipped, []string{a}) {
			t.Errorf("skipped: %v", out.Skipped)
		}
		for k, want := range map[string]string{a: "idea", b: "to-shape", c: "idea", d: "dropped"} {
			if st, _ := w.state(k); st != want {
				t.Errorf("%s is in %s; want %s", k, st, want)
			}
		}
		if st := w.get(w.lead, key).State; st != "approved" {
			t.Errorf("%s is %s; want approved", key, st)
		}

		// The proposal keeps what the approval did of each move, from the
		// state the arc stood in, and proposal.approved carries each move's
		// outcome and a refusal's code.
		want := []api.ProposalArc{
			{Key: a, Title: "Checkout redesign", From: "Idea", To: "To shape", Outcome: api.OutcomeSkipped},
			{Key: b, Title: "Seats for four", From: "Idea", To: "To shape", Outcome: api.OutcomeMade},
			{Key: c, Title: "Gift cards for teams", From: "Idea", To: "To shape", Outcome: api.OutcomeRefused, Code: problem.CodeVersionConflict, Detail: out.Refused[0].Detail},
			{Key: d, Title: "Old games", From: "Idea", To: "Dropped", Outcome: api.OutcomeMade},
		}
		if got := w.get(w.coord, key).Arcs; !slices.Equal(got, want) {
			t.Errorf("approved arcs:\n got %+v\nwant %+v", got, want)
		}
		var raw string
		if err := w.Store().R.QueryRowContext(context.Background(), "SELECT payload FROM event WHERE type = 'proposal.approved' ORDER BY seq DESC LIMIT 1").Scan(&raw); err != nil {
			t.Fatal(err)
		}
		var pl struct {
			Outcome []struct{ Key, Outcome, Code string }
		}
		if err := json.Unmarshal([]byte(raw), &pl); err != nil {
			t.Fatal(err)
		}
		if len(pl.Outcome) != 4 || pl.Outcome[0].Outcome != "skipped" || pl.Outcome[1].Key != b || pl.Outcome[1].Outcome != "made" ||
			pl.Outcome[2].Outcome != "refused" || pl.Outcome[2].Code != problem.CodeVersionConflict || strings.Contains(raw, "detail") {
			t.Errorf("proposal.approved: %s", raw)
		}
		w.Check(t)
	})
}

// TestArcsMoveDirect (BAT-231, BAT-D32): arcs.move sent directly makes
// each move with the caller's own authority. With agents_may_shape on, an
// agent at the arcs permission's edit level shapes one arc in the same
// command that refuses its drop of another (a person's) and the move of a
// ticket that is not an arc along an edge open to it; a command whose every move is refused is refused whole,
// one refusal as ticket.transition answers it, and several naming each.
// skip without a proposal is refused.
func TestArcsMoveDirect(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		a, b := w.arc("Checkout redesign"), w.arc("Seats for four")
		// The task has its goal, so its move from backlog to ready passes
		// alone: only the arcs-only check refuses it.
		var tk api.TicketCreateOut
		w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("t"), "title": "Login fails on Safari",
			"summary": body{"goal": "Safari users sign in."}}).WantStatus(t, http.StatusCreated).JSON(t, &tk)
		edit := w.Agent("arcs-1", "box-z", "coordinator", apitest.WithScopes("read", "write", "arcs"))
		send := func(moves ...body) *apitest.Response {
			return edit.Call("arcs.move", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("m"), "moves": moves})
		}
		shapeA := body{"key": a, "to": "to-shape", "expected_version": 1}
		dropB := body{"key": b, "to": "dropped", "expected_version": 1, "reason": "Nobody plays them."}
		send(shapeA).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)

		cfg, v := w.config(apitest.PA)
		cfg["agents_may_shape"] = true
		w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("cfg"), "expected_version": v, "config": cfg}).
			WantStatus(t, http.StatusOK)
		edit.Call("arcs.move", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("m"), "moves": []body{shapeA}, "skip": []string{a}}).
			WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
		var out api.ArcsMoveOut
		send(shapeA, dropB, body{"key": tk.Ticket.Key, "to": "ready", "expected_version": 1}).WantStatus(t, http.StatusOK).JSON(t, &out)
		if len(out.Moved) != 1 || out.Moved[0] != (api.ArcMoved{Key: a, State: "to-shape", Version: 2}) || out.EventSeq == 0 {
			t.Errorf("moved: %+v at %d", out.Moved, out.EventSeq)
		}
		if len(out.Refused) != 2 || out.Refused[0].Key != b || out.Refused[0].Code != problem.CodeHumanOnly ||
			out.Refused[1].Key != tk.Ticket.Key || out.Refused[1].Code != problem.CodeInvalidReference {
			t.Errorf("refused: %+v", out.Refused)
		}
		if st, _ := w.state(b); st != "idea" {
			t.Errorf("%s is in %s; want idea", b, st)
		}
		if st, v := w.state(tk.Ticket.Key); st != "backlog" || v != 1 {
			t.Errorf("%s is in %s at version %d; want backlog at 1", tk.Ticket.Key, st, v)
		}
		p := send(dropB, body{"key": a, "to": "to-shape", "expected_version": 1}).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		if len(p.Violations) != 2 || p.Violations[1].Code != problem.CodeVersionConflict {
			t.Errorf("none applies: %+v", p)
		}
		w.Check(t)
	})
}

// TestArcsMoveApplyFails (BAT-231): a write that fails after a move is
// made fails the whole command, so the moves made before it are undone
// and the approval leaves its proposal pending; it is no refusal of that
// move alone. A trigger fails the second arc's write; once it is gone the
// same approval applies both moves.
func TestArcsMoveApplyFails(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		a, b := w.arc("Checkout redesign"), w.arc("Fails to move")
		shape := func(key string) body { return body{"key": key, "to": "to-shape", "expected_version": 1} }
		key := w.proposed(w.coord, apitest.PA, "arcs.move", nil, body{"moves": []body{shape(a), shape(b)}})

		ctx, db := context.Background(), w.Store().W
		create, drop := []string{
			`CREATE TRIGGER fail_move BEFORE UPDATE ON ticket WHEN NEW.title = 'Fails to move' BEGIN SELECT RAISE(ABORT, 'the move fails'); END`,
		}, "DROP TRIGGER fail_move"
		if engine == store.Postgres {
			create = []string{
				`CREATE FUNCTION fail_move() RETURNS trigger LANGUAGE plpgsql AS 'BEGIN RAISE EXCEPTION ''the move fails''; END'`,
				`CREATE TRIGGER fail_move BEFORE UPDATE ON ticket FOR EACH ROW WHEN (NEW.title = 'Fails to move') EXECUTE FUNCTION fail_move()`,
			}
			drop = "DROP TRIGGER fail_move ON ticket"
		}
		for _, q := range create {
			if _, err := db.ExecContext(ctx, q); err != nil {
				t.Fatal(err)
			}
		}
		w.AllowInternal()
		w.lead.Call("arcs.move", w.params(key), w.approval(key)).WantStatus(t, http.StatusInternalServerError)
		for _, k := range []string{a, b} {
			if st, v := w.state(k); st != "idea" || v != 1 {
				t.Errorf("%s is in %s at version %d; want idea at 1", k, st, v)
			}
		}
		if v := w.get(w.lead, key); v.State != "pending" {
			t.Errorf("%s is %s; want pending", key, v.State)
		}

		if _, err := db.ExecContext(ctx, drop); err != nil {
			t.Fatal(err)
		}
		var out api.ArcsMoveOut
		w.lead.Call("arcs.move", w.params(key), w.approval(key)).WantStatus(t, http.StatusOK).JSON(t, &out)
		if len(out.Moved) != 2 || len(out.Refused) != 0 {
			t.Errorf("after the trigger: moved %+v, refused %+v", out.Moved, out.Refused)
		}
		w.Check(t)
	})
}
