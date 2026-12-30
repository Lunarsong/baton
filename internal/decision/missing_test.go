package decision_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestPicturesNotInDecision (R297): an agent's decision about a ticket
// where it attached a picture in the last 6 hours, citing it nowhere, is
// kept with pictures_not_in_decision under fields.context listing that
// picture's cite line and images entry, never one attached 6 hours and a
// minute ago; citing it clears the warning; "see the ticket" with no
// picture cited warns and lists the agent's pictures there; a person's
// decision is never checked. Guard: pictures_not_in_decision_warning.
func TestPicturesNotInDecision(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		pa7, pa8 := w.ticket(), w.ticket()
		fresh := w.InsertAttachment(t, pa7, "image/png", 640, 400, "impl-1")
		old := w.InsertAttachment(t, pa7, "image/png", 640, 400, "impl-1")
		older := w.InsertAttachment(t, pa8, "image/png", 640, 400, "impl-1")
		shift := func(id string, ms int64) {
			if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE attachment SET created_at = created_at - ? WHERE id = ?", ms, id); err != nil {
				t.Fatal(err)
			}
		}
		shift(fresh, 6*3600*1000-60000)
		shift(old, 6*3600*1000+60000)
		shift(older, 7*3600*1000)
		// Another agent's fresh picture there is not this agent's to cite.
		w.Agent("impl-2", "box-c", "implementer")
		theirs := w.InsertAttachment(t, pa7, "image/png", 640, 400, "impl-2")
		missing := func(ws []problem.Violation) string {
			for _, v := range ws {
				if v.Code == problem.CodePicturesNotInDecision && v.Field == "fields.context" {
					return v.Detail
				}
			}
			return ""
		}
		out := w.raise(w.impl, w.request("", "role:owner", nil, body{"about": []string{pa7}, "context": "The receipt rounds per line now."}))
		if d := missing(out.Warnings); !strings.Contains(d, fresh) || !strings.Contains(d, "](attachment:"+fresh+")") ||
			!strings.Contains(d, `{"image":"attachment:`+fresh+`"`) || strings.Contains(d, old) || strings.Contains(d, theirs) {
			t.Errorf("a decision leaving out the picture of 5h59 ago: %q; want %s listed with its cite line and images entry, not %s nor impl-2's %s", d, fresh, old, theirs)
		}
		if d := missing(out.Warnings); !strings.Contains(d, "The decision does not cite the picture you attached to a ticket it is about") {
			t.Errorf("one picture left out: %q; want it named in the singular", d)
		}
		// It says the call too, which works as it is written, also when the
		// text names the picture's file (BAT-309; guard
		// pictures_not_in_decision_call). An amendment that leaves the
		// picture out says it again, at the version it has then.
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE attachment SET filename = 'panel-b.png' WHERE id = ?", fresh); err != nil {
			t.Fatal(err)
		}
		out = w.raise(w.impl, w.request("", "role:owner", nil, body{"about": []string{pa7}, "context": "Panel B is panel-b.png."}))
		call := func(version int64) string {
			return fmt.Sprintf("decision.amend on %s, expected_version %d (send every option again)", out.Decision.Key, version)
		}
		if d := missing(out.Warnings); !strings.Contains(d, call(out.Decision.Version)) || unshown(t, out.Warnings) != "" {
			t.Errorf("a decision that names the picture's file: %+v; want one warning, saying %q", out.Warnings, call(out.Decision.Version))
		}
		var amended api.DecisionAmendOut
		w.impl.Call("decision.amend", apitest.P{"key": out.Decision.Key}, body{"expected_version": out.Decision.Version, "fields": body{"urgency": "high"}}).
			WantStatus(t, http.StatusOK).JSON(t, &amended)
		d := missing(amended.Warnings)
		if amended.Decision.Version == out.Decision.Version || !strings.Contains(d, call(amended.Decision.Version)) || unshown(t, amended.Warnings) != "" {
			t.Fatalf("an amendment that leaves the picture out: %q; want it to say %q", d, call(amended.Decision.Version))
		}
		entry := entriesIn(t, d)
		w.impl.Call("decision.amend", apitest.P{"key": out.Decision.Key}, body{"expected_version": amended.Decision.Version,
			"options": pictureOptions([]body{{"image": entry[0].Image, "caption": entry[0].Caption}}, nil)}).WantStatus(t, http.StatusOK).JSON(t, &amended)
		if got := w.get(w.lead, out.Decision.Key).Options; len(got[0].Images) != 1 || got[0].Images[0].Image != "attachment:"+fresh || missing(amended.Warnings) != "" {
			t.Errorf("after the call it names: options %+v, warnings %+v; want %s in the first and no more of it", got, amended.Warnings, fresh)
		}
		out = w.raise(w.impl, w.request("", "role:owner", nil, body{"about": []string{pa7}, "context": "Now: ![The receipt](attachment:" + fresh + ")"}))
		if d := missing(out.Warnings); d != "" {
			t.Errorf("a decision citing the picture: %q; want no warning", d)
		}
		out = w.raise(w.impl, w.request("", "role:owner", nil, body{"about": []string{pa8}, "context": "See the ticket for the screenshot."}))
		if d := missing(out.Warnings); !strings.Contains(d, `says "See the ticket" but cites no picture`) || !strings.Contains(d, older) {
			t.Errorf("a decision saying see the ticket: %q; want the warning listing %s", d, older)
		}
		// Only images count as pictures: a cited SVG is none, and a fresh
		// one left out is not listed.
		svg := w.InsertAttachment(t, pa8, "image/svg+xml", 640, 400, "impl-1")
		out = w.raise(w.impl, w.request("", "role:owner", nil, body{"about": []string{pa8}, "context": "The flow is attached: ![The flow](attachment:" + svg + ")"}))
		if d := missing(out.Warnings); !strings.Contains(d, `says "attached" but cites no picture`) || !strings.Contains(d, older) || strings.Contains(d, svg) {
			t.Errorf("a decision citing only an SVG: %q; want the warning listing %s, not the SVG %s", d, older, svg)
		}
		out = w.raise(w.lead, w.request("", "role:owner", nil, body{"about": []string{pa7}, "context": "See the ticket for the screenshot."}))
		if d := missing(out.Warnings); d != "" {
			t.Errorf("a person's decision: %q; want no warning", d)
		}
	})
}

// TestPicturesAnotherDecisionShows (BAT-229; guard
// pictures_shown_elsewhere): the warning on the pictures an agent attached
// in the last 6 hours lists and counts none that another decision still
// shows: one open or answered. A picture shown only by a decision
// withdrawn, moot, superseded or reclassified, or by the one this decision
// supersedes, is listed: whoever answers sees it nowhere. A decision that says "attached"
// and cites nothing is told of each picture, shown elsewhere or not.
func TestPicturesAnotherDecisionShows(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		missing := func(ws []problem.Violation) string {
			for _, v := range ws {
				if v.Code == problem.CodePicturesNotInDecision {
					return v.Detail
				}
			}
			return ""
		}
		raise := func(tk, context string, more body) api.DecisionRaiseOut {
			t.Helper()
			f := body{"about": []string{tk}, "context": context}
			for k, v := range more {
				f[k] = v
			}
			return w.raise(w.impl, w.request("technical", "role:reviewer", nil, f))
		}
		const plain = "The receipt rounds per line now."
		showing := func(id string) string { return plain + " ![The receipt](attachment:" + id + ")" }

		tk := w.ticket()
		shown := w.InsertAttachment(t, tk, "image/png", 640, 400, "impl-1")
		first := raise(tk, showing(shown), nil).Decision.Key
		if d := missing(raise(tk, plain, nil).Warnings); d != "" {
			t.Errorf("a second decision, the ticket's one picture in the first: %q; want no warning", d)
		}
		left := w.InsertAttachment(t, tk, "image/png", 640, 400, "impl-1")
		if d := missing(raise(tk, plain, nil).Warnings); !strings.Contains(d, "does not cite the picture you attached") ||
			!strings.Contains(d, left) || strings.Contains(d, shown) {
			t.Errorf("with a picture no decision shows: %q; want %s alone, in the singular, not %s", d, left, shown)
		}
		if d := missing(raise(tk, "The receipt as it is, attached.", nil).Warnings); !strings.Contains(d, left) || strings.Contains(d, shown) {
			t.Errorf("one that says attached, a picture shown nowhere: %q; want %s alone", d, left)
		}

		w.answer(w.rev, first, body{"kind": "option", "option": "A"}).WantStatus(t, http.StatusCreated)
		if d := missing(raise(tk, plain, nil).Warnings); !strings.Contains(d, left) || strings.Contains(d, shown) {
			t.Errorf("once the first is answered: %q; want %s alone, not %s", d, left, shown)
		}
		next := raise(tk, plain, body{"supersedes": first})
		if d := missing(next.Warnings); !strings.Contains(d, "none of 2 pictures") || !strings.Contains(d, left) || !strings.Contains(d, shown) {
			t.Errorf("one that supersedes the first: %q; want both %s and %s, which it leaves behind", d, shown, left)
		}
		w.answer(w.rev, next.Decision.Key, body{"kind": "option", "option": "A"}).WantStatus(t, http.StatusCreated)
		if d := missing(raise(tk, plain, nil).Warnings); !strings.Contains(d, shown) {
			t.Errorf("once the first is superseded: %q; want %s, which no decision that stands shows", d, shown)
		}

		other := w.ticket()
		gone := w.InsertAttachment(t, other, "image/png", 640, 400, "impl-1")
		dropped := raise(other, showing(gone), nil).Decision
		w.impl.Call("decision.withdraw", apitest.P{"key": dropped.Key}, body{"expected_version": dropped.Version, "reason": "Asked too early"}).
			WantStatus(t, http.StatusOK)
		if d := missing(raise(other, plain, nil).Warnings); !strings.Contains(d, gone) {
			t.Errorf("a picture only a withdrawn decision shows: %q; want %s", d, gone)
		}

		closed := w.ticket()
		moot := w.InsertAttachment(t, closed, "image/png", 640, 400, "impl-1")
		w.raise(w.impl, w.request("technical", "role:reviewer", []string{closed}, body{"context": showing(moot)}))
		w.closeTicket(closed)
		if d := missing(raise(closed, plain, nil).Warnings); !strings.Contains(d, moot) {
			t.Errorf("a picture only a moot decision shows: %q; want %s", d, moot)
		}

		again := w.ticket()
		moved := w.InsertAttachment(t, again, "image/png", 640, 400, "impl-1")
		old := w.raise(w.impl, w.request("technical", "role:reviewer", []string{again}, body{"context": showing(moved)})).Decision.Key
		w.answer(w.rev, old, body{"kind": "option", "option": "A"}).WantStatus(t, http.StatusCreated)
		w.reclassify(w.lead, old, "scope").WantStatus(t, http.StatusOK)
		if d := missing(raise(again, plain, nil).Warnings); d != "" {
			t.Errorf("a picture a reclassified decision's successor shows: %q; want no warning", d)
		}
		w.closeTicket(again)
		if d := missing(raise(again, plain, nil).Warnings); !strings.Contains(d, moved) {
			t.Errorf("once the successor is moot: %q; want %s, which only the reclassified decision shows", d, moved)
		}

		third := w.ticket()
		only := w.InsertAttachment(t, third, "image/png", 640, 400, "impl-1")
		raise(third, showing(only), nil)
		if d := missing(raise(third, "The receipt as it is, attached.", nil).Warnings); !strings.Contains(d, `says "attached" but cites no picture`) || !strings.Contains(d, only) {
			t.Errorf("one that says attached, its picture in another decision: %q; want its own warning, naming %s", d, only)
		}
	})
}

// TestPicturesNotInDecisionRefused (R297, R298): under agent_checks
// refuse, an agent's decision leaving out seven fresh pictures with long
// names in a three-byte script, "<" and "&" among them, is refused, 422
// pictures_not_in_decision, within the 1,536-byte envelope, its fix
// naming the first picture; no decision is stored and no check is
// recorded; a person's decision is kept. Guard: agent_checks_refuse.
func TestPicturesNotInDecisionRefused(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		pa7 := w.ticket()
		var first string
		for i := 0; i < 7; i++ {
			id := w.InsertAttachment(t, pa7, "image/png", 640, 400, "impl-1")
			if i == 0 {
				first = id
			}
			if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE attachment SET filename = ? WHERE id = ?",
				strings.Repeat("請<&", 66)+".png", id); err != nil {
				t.Fatal(err)
			}
		}
		var cfg api.ConfigGetOut
		w.lead.Call("config.get", apitest.P{"ws": "PA"}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
		cfg.Config.AgentChecks = "refuse"
		w.lead.Call("config.change", apitest.P{"ws": "PA"}, body{"expected_version": cfg.ConfigVersion, "config": cfg.Config}).WantStatus(t, http.StatusOK)
		decisions := w.count("SELECT COUNT(*) FROM decision")
		ask := func() body {
			return w.request("", "role:owner", nil, body{"about": []string{pa7}, "context": "The receipt rounds per line now."})
		}
		p := wantRefusal(t, "pictures left out", w.tryRaise(w.impl, ask()), http.StatusUnprocessableEntity, problem.CodePicturesNotInDecision)
		if len(p.Violations) != 1 || !strings.Contains(p.Violations[0].Detail, first) {
			t.Errorf("the refusal's violations %+v; want the warning naming %s", p.Violations, first)
		}
		if strings.Contains(p.Violations[0].Detail, "decision.amend") {
			t.Errorf("the refusal %q names a decision that is not kept", p.Violations[0].Detail)
		}
		if n, c := w.count("SELECT COUNT(*) FROM decision"), w.count("SELECT COUNT(*) FROM agent_check"); n != decisions || c != 0 {
			t.Errorf("after the refusal: %d decisions, want %d; %d agent checks, want none", n, decisions, c)
		}
		w.raise(w.lead, ask())
	})
}

// TestPicturesNotInDecisionBounded (R299): an agent's decision leaving out
// seven fresh pictures with long names in a three-byte script, "<" and
// "&" among them, is kept with one pictures_not_in_decision warning that
// lists six of them by their cite lines, then "And 1 more" with the read
// that lists them all, in at most 1 KB.
func TestPicturesNotInDecisionBounded(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		pa7 := w.ticket()
		for i := 0; i < 7; i++ {
			id := w.InsertAttachment(t, pa7, "image/png", 640, 400, "impl-1")
			if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE attachment SET filename = ? WHERE id = ?",
				strings.Repeat("請<&", 66)+".png", id); err != nil {
				t.Fatal(err)
			}
		}
		out := w.raise(w.impl, w.request("", "role:owner", nil, body{"about": []string{pa7}, "context": "The receipt rounds per line now."}))
		var got []problem.Violation
		for _, v := range out.Warnings {
			if v.Code == problem.CodePicturesNotInDecision {
				got = append(got, v)
			}
		}
		n := core.EncodedLen(got)
		t.Logf("the pictures warning: %d bytes", n)
		if len(got) != 1 || strings.Count(got[0].Detail, "](attachment:") != 6 || n > 1024 ||
			!strings.Contains(got[0].Detail, "And 1 more: baton call attachment.list key="+pa7+" lists it.") {
			t.Errorf("seven pictures left out: %d bytes, %+v; want one warning listing 6 cite lines, then 1 more with attachment.list key=%s, in at most 1,024 bytes",
				n, got, pa7)
		}
		// Names of the widest characters leave room for fewer: they are
		// counted, and the call is there still.
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE attachment SET filename = ?", strings.Repeat("請", 196)+".png"); err != nil {
			t.Fatal(err)
		}
		got = nil
		for _, v := range w.raise(w.impl, w.request("", "role:owner", nil, body{"about": []string{pa7}, "context": "The receipt rounds per line now."})).Warnings {
			if v.Code == problem.CodePicturesNotInDecision {
				got = append(got, v)
			}
		}
		if n = core.EncodedLen(got); len(got) != 1 || n > 1024 || !strings.Contains(got[0].Detail, " with decision.amend on ") ||
			!strings.Contains(got[0].Detail, fmt.Sprintf(" And %d more: baton call attachment.list key=%s lists them.", 7-strings.Count(got[0].Detail, "](attachment:"), pa7)) {
			t.Errorf("seven pictures with wide names: %d bytes, %+v; want the call, those listed and the rest counted, in at most 1,024 bytes", n, got)
		}
	})
}
