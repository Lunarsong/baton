package decision_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// pic is a picture as a raise or an answer sends it.
func pic(id, caption, alt string) body {
	b := body{"image": "attachment:" + id}
	if caption != "" {
		b["caption"] = caption
	}
	if alt != "" {
		b["alt"] = alt
	}
	return b
}

// pictureOptions are two options, each with its pictures.
func pictureOptions(a, b []body) []any {
	opts := options()
	opts[0].(body)["images"] = a
	opts[1].(body)["images"] = b
	return opts
}

// TestDecisionPictures: an agent raises a decision about a ticket with two
// pictures in each option and one on its look (R133; slice 4 plan,
// section 2). decision.get gives each in the raiser's order with its
// caption and alt text, and refs naming each attachment, who attached it
// and its size; the card leaves the alt text out and lists compact refs;
// decision.list's row counts the pictures; the answer's pictures are
// stored, shown under its comment and copied into its decision entry byte
// for byte, whose read lists their refs; each reference is recorded in
// attachment_ref.
func TestDecisionPictures(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		pa7 := w.ticket()
		var shots []string
		for i := 0; i < 6; i++ {
			shots = append(shots, w.InsertAttachment(t, pa7, "image/png", 1280, 800, "impl-1"))
		}
		b := w.request("", "role:owner", nil, body{"about": []string{pa7},
			"looks": []any{body{"url": "https://previews.example.org/arcs.html", "label": "Arcs page (mock-up)", "kind": "design",
				"image": "attachment:" + shots[4]}}})
		b["options"] = pictureOptions(
			[]body{pic(shots[0], "On a desktop", "The arcs page as one list."), pic(shots[1], "On a phone", "")},
			[]body{pic(shots[2], "On a desktop", ""), pic(shots[3], "On a phone", "")})
		raised := w.raise(w.impl, b)
		key := raised.Decision.Key

		v := w.get(w.lead, key)
		if got := len(v.Options[0].Images) + len(v.Options[1].Images); got != 4 {
			t.Fatalf("pictures %d", got)
		}
		if im := v.Options[0].Images[0]; im.Image != "attachment:"+shots[0] || im.Caption != "On a desktop" || im.Alt == "" {
			t.Errorf("the first picture %+v", im)
		}
		if v.Looks[0].Image != "attachment:"+shots[4] {
			t.Errorf("the look's picture %+v", v.Looks[0])
		}
		if len(v.Refs) != 5 || v.Refs[0].ID != shots[0] || v.Refs[0].Attached == nil || v.Refs[0].Width != 1280 || v.Refs[0].State != "ready" ||
			v.Refs[0].Ticket != pa7 || v.Refs[0].MediaType != "image/png" {
			t.Errorf("refs %+v", v.Refs)
		}
		var card api.DecisionGetOut
		w.lead.CallQuery("decision.get", apitest.P{"key": key}, url.Values{"view": {"card"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &card)
		if im := card.Decision.Options[0].Images[0]; im.Alt != "" || im.Caption != "On a desktop" {
			t.Errorf("the card's first picture %+v", im)
		}
		if r := card.Decision.Refs; len(r) != 5 || r[0].Attached != nil || r[0].MediaType != "" || r[0].Width != 1280 {
			t.Errorf("the card's refs %+v", r)
		}
		if rows := w.list(w.lead, url.Values{"q": {""}}).Decisions; len(rows) == 0 || rows[0].Pictures != 5 {
			t.Errorf("rows %+v", rows)
		}
		if n := w.count("SELECT COUNT(*) FROM attachment_ref WHERE object = 'decision'"); n != 5 {
			t.Errorf("%d attachment_ref rows for the decision", n)
		}

		// The answer's pictures, under its comment and in its entry.
		ans := w.answered(w.lead, key, body{"kind": "option", "option": "B", "comment": "B, with the card's last four digits.",
			"images": []body{pic(shots[5], "Suggested wording", "The refused-code message.")}})
		v = w.get(w.lead, key)
		if a := v.EffectiveAnswer; a == nil || len(a.Images) != 1 || a.Images[0].Alt != "The refused-code message." {
			t.Fatalf("the answer %+v", v.EffectiveAnswer)
		}
		if len(v.Refs) != 6 || v.Refs[5].ID != shots[5] {
			t.Errorf("refs after the answer %+v", v.Refs)
		}
		var stored string
		stored = w.text("SELECT images FROM decision_answer WHERE id = ?", ans.Answer)
		if !strings.Contains(stored, shots[5]) {
			t.Errorf("the answer's row: %s", stored)
		}
		for _, e := range ans.EntriesCreated {
			ev := w.entry(e.Ticket, e.Entry)
			raw, _ := json.Marshal(ev.Decision)
			if !strings.Contains(string(raw), `"caption":"Suggested wording"`) {
				t.Errorf("the decision entry's fields %s", raw)
			}
			// The entry's read lists the picture it shows, from the
			// answer's references.
			if len(ev.Refs) != 1 || ev.Refs[0].ID != shots[5] || ev.Refs[0].Attached == nil {
				t.Errorf("the decision entry's refs %+v", ev.Refs)
			}
		}
		w.Check(t)
	})
}

// TestDecisionPictureRefusals: a picture of another workspace, a file that
// is no picture and a redacted picture are each refused with
// invalid_reference naming the field, and nothing is recorded.
func TestDecisionPictureRefusals(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		pa7 := w.ticket()
		png := w.InsertAttachment(t, pa7, "image/png", 640, 400, "impl-1")
		elsewhere := w.InsertAttachment(t, w.ticketIn("PB"), "image/png", 640, 400, "impl-1")
		pdf := w.InsertAttachment(t, pa7, "application/pdf", 0, 0, "impl-1")
		gone := w.InsertAttachment(t, pa7, "image/png", 640, 400, "impl-1")
		w.RedactAttachmentRow(t, gone)

		withdrawn := w.InsertAttachment(t, pa7, "image/png", 640, 400, "impl-1")
		w.withdrawRow(withdrawn)

		// field keeps the option's index, which the forms read; detail says
		// the option as its writer does, by key and label.
		refused := func(id string, about []string, field, says string) {
			t.Helper()
			b := w.request("", "role:owner", nil, body{"about": about})
			b["options"] = pictureOptions([]body{pic(png, "", "")}, []body{pic(id, "", "")})
			p := problemOf(t, w.tryRaise(w.impl, b).WantStatus(t, 422))
			found := p.Field == field
			for _, v := range p.Violations {
				found = found || v.Field == field
			}
			if p.Code != "invalid_reference" || !found {
				t.Errorf("%s: %s %s %+v", id, p.Code, p.Field, p.Violations)
			}
			if says = "Picture 1 of option B (Gift card first) names " + id + says; !strings.HasPrefix(p.Detail, says) || strings.Contains(p.Detail, "options[") {
				t.Errorf("%s: the detail %q; want %q", id, p.Detail, says)
			}
		}
		refused(elsewhere, []string{pa7}, "options[1].images[0].image", ", which is no attachment of PA.")
		refused(pdf, []string{pa7}, "options[1].images[0].image", ", a file of type application/pdf: a picture is")
		refused(gone, []string{pa7}, "options[1].images[0].image", ", which is redacted.")
		refused(withdrawn, []string{pa7}, "options[1].images[0].image", ", which is withdrawn.")
		// A picture is no text: the fix offers no code span.
		b := w.request("", "role:owner", nil, body{"about": []string{pa7}})
		b["options"] = pictureOptions([]body{pic(elsewhere, "", "")}, nil)
		if p := problemOf(t, w.tryRaise(w.impl, b).WantStatus(t, 422)); p.Fix != "Attach the file to a ticket of PA, then name it." {
			t.Errorf("an unknown picture's fix: %q", p.Fix)
		}
		// An option whose look names no look, its label long.
		look := w.request("", "role:owner", nil, body{"about": []string{pa7}})
		opts := options()
		opts[1].(body)["look"], opts[1].(body)["label"] = body{"n": 2}, "Gift card first, then the code, as the terms page has it"
		look["options"] = opts
		if p := problemOf(t, w.tryRaise(w.impl, look).WantStatus(t, 422)); p.Field != "options[1].look.n" ||
			p.Detail != "The look of option B (Gift card first, then the code, as the…) names look 2, and the decision has 0." {
			t.Errorf("a look of none: %s %q; want options[1].look.n, and option B by its label cut to 40 characters", p.Field, p.Detail)
		}
		// A decision about no ticket, with another workspace's picture.
		b = w.request("", "role:owner", nil, nil)
		b["options"] = pictureOptions([]body{pic(elsewhere, "", "")}, nil)
		if p := problemOf(t, w.tryRaise(w.impl, b).WantStatus(t, 422)); p.Code != "invalid_reference" {
			t.Errorf("another workspace's picture, no ticket: %+v", p)
		}
		if n := w.count("SELECT COUNT(*) FROM attachment_ref"); n != 0 {
			t.Errorf("%d attachment_ref rows after refusals", n)
		}
		if n := w.count("SELECT COUNT(*) FROM decision"); n != 0 {
			t.Errorf("%d decisions after refusals", n)
		}
	})
}

// withdrawRow marks attachment id withdrawn, as attachment.withdraw does.
func (w *world) withdrawRow(id string) {
	w.t.Helper()
	if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE attachment SET withdrawn_seq = 1, withdrawn_at = ?, withdrawn_by = 'system' WHERE id = ?",
		w.Clock.NowMs(), id); err != nil {
		w.t.Fatal(err)
	}
}

// TestDecisionPicturesAboutFull: a picture's ticket never takes about past
// its 20 tickets. A raise about 20 tickets with a picture on a 21st is
// refused with invalid_reference naming the field (guard
// decision_picture_ticket); so is an amendment that drops the ticket a
// kept picture lives on for a 20th other (guard decision_picture_amend).
func TestDecisionPicturesAboutFull(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		var keys []string
		for range 21 {
			keys = append(keys, w.ticket())
		}
		first := w.InsertAttachment(t, keys[0], "image/png", 640, 400, "impl-1")
		last := w.InsertAttachment(t, keys[20], "image/png", 640, 400, "impl-1")
		wantRefused := func(what string, r *apitest.Response, field string) {
			t.Helper()
			p := problemOf(t, r.WantStatus(t, 422))
			found := p.Field == field
			for _, v := range p.Violations {
				found = found || v.Field == field
			}
			if p.Code != "invalid_reference" || !found {
				t.Errorf("%s: %s %s %+v", what, p.Code, p.Field, p.Violations)
			}
		}
		b := w.request("", "role:owner", nil, body{"about": keys[:20]})
		b["options"] = pictureOptions([]body{pic(first, "", "")}, []body{pic(last, "", "")})
		wantRefused("raise about 20, a picture on a 21st", w.tryRaise(w.impl, b), "options[1].images[0].image")

		// Another workspace's picture never takes about's room (R228):
		// about 19, that picture first and one on a 20th ticket, which
		// joins; only the other workspace's is refused. Its ticket's number
		// is one PA has too.
		elsewhere := w.InsertAttachment(t, w.ticketIn("PB"), "image/png", 640, 400, "impl-1")
		b = w.request("", "role:owner", nil, body{"about": keys[1:20]})
		b["options"] = pictureOptions([]body{pic(elsewhere, "", "")}, []body{pic(last, "", "")})
		p := problemOf(t, w.tryRaise(w.impl, b).WantStatus(t, 422))
		var fields []string
		for _, f := range append([]string{p.Field}, func() (out []string) {
			for _, v := range p.Violations {
				out = append(out, v.Field)
			}
			return out
		}()...) {
			if f != "" && !slices.Contains(fields, f) {
				fields = append(fields, f)
			}
		}
		if strings.Join(fields, ",") != "options[0].images[0].image" {
			t.Errorf("another workspace's picture and one on a 20th ticket: refused on %v (%s); want options[0].images[0].image alone", fields, p.Detail)
		}

		b = w.request("", "role:owner", nil, body{"about": keys[:20]})
		b["options"] = pictureOptions([]body{pic(first, "", "")}, nil)
		key := w.raise(w.impl, b).Decision.Key
		wantRefused("amend dropping the picture's ticket for a 20th other", w.impl.Call("decision.amend", apitest.P{"key": key},
			body{"expected_version": w.get(w.lead, key).Version, "fields": body{"about": keys[1:21]}}), "options[0].images[0].image")
	})
}

// TestDecisionPicturesLinkTheirTicket (R223.3): a decision whose picture
// lives on a ticket it neither blocks nor is about gains that ticket in
// about, in decision.raise, decision.amend and decision.record, and the
// reply's pictures_linked warning names it; the answer is then written
// there too. An amendment that drops such a ticket from about keeps it
// while the picture stays. Guard decision_pictures_link.
func TestDecisionPicturesLinkTheirTicket(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		pa7, pa9, pa11 := w.ticket(), w.ticket(), w.ticket()
		on7 := w.InsertAttachment(t, pa7, "image/png", 640, 400, "impl-1")
		on9 := w.InsertAttachment(t, pa9, "image/png", 640, 400, "impl-1")
		on11 := w.InsertAttachment(t, pa11, "image/png", 640, 400, "impl-1")
		linked := func(what string, warnings []problem.Violation, keys ...string) {
			t.Helper()
			var got []problem.Violation
			for _, v := range warnings {
				if v.Code == "pictures_linked" {
					got = append(got, v)
				}
			}
			if len(keys) == 0 {
				if len(got) != 0 {
					t.Errorf("%s: warnings %+v; want no pictures_linked", what, warnings)
				}
				return
			}
			if len(got) != 1 || got[0].Field != "fields.about" {
				t.Fatalf("%s: warnings %+v; want one pictures_linked on fields.about", what, warnings)
			}
			for _, k := range keys {
				if !strings.Contains(got[0].Detail, k) {
					t.Errorf("%s: %q does not name %s", what, got[0].Detail, k)
				}
			}
		}
		about := func(key string, want ...string) {
			t.Helper()
			if got := strings.Join(w.get(w.lead, key).About, ","); got != strings.Join(want, ",") {
				t.Errorf("%s is about %s; want %s", key, got, strings.Join(want, ","))
			}
		}

		// Raised about no ticket, its pictures on PA-9 and PA-7.
		b := w.request("", "role:owner", nil, nil)
		b["options"] = pictureOptions([]body{pic(on9, "", "")}, []body{pic(on7, "", "")})
		out := w.raise(w.impl, b)
		linked("raise about nothing", out.Warnings, pa9, pa7)
		about(out.Decision.Key, pa7, pa9)

		// Raised blocking PA-7 and about nothing, a picture on PA-7 and a
		// look's on PA-9: only PA-9 joins.
		b = w.request("", "role:owner", []string{pa7}, body{"looks": []body{{"url": "https://previews.example.org/a.html", "label": "Mock-up",
			"kind": "design", "image": "attachment:" + on9}}})
		b["options"] = pictureOptions([]body{pic(on7, "", "")}, nil)
		out = w.raise(w.impl, b)
		linked("raise blocking PA-7", out.Warnings, pa9)
		about(out.Decision.Key, pa9)

		// Raised about both: nothing to link.
		b = w.request("", "role:owner", nil, body{"about": []string{pa7, pa9}})
		b["options"] = pictureOptions([]body{pic(on7, "", "")}, []body{pic(on9, "", "")})
		out = w.raise(w.impl, b)
		linked("raise about both", out.Warnings)
		key := out.Decision.Key

		// An amendment dropping PA-9 from about keeps it while its picture
		// stays; one adding a picture on PA-11 adds PA-11.
		var am api.DecisionAmendOut
		w.impl.Call("decision.amend", apitest.P{"key": key}, body{"expected_version": w.get(w.lead, key).Version,
			"fields": body{"about": []string{pa7}}}).WantStatus(t, http.StatusOK).JSON(t, &am)
		linked("amend dropping PA-9", am.Warnings, pa9)
		about(key, pa7, pa9)
		am = api.DecisionAmendOut{}
		w.impl.Call("decision.amend", apitest.P{"key": key}, body{"expected_version": w.get(w.lead, key).Version,
			"options": pictureOptions([]body{pic(on7, "", "")}, []body{pic(on11, "", "")})}).WantStatus(t, http.StatusOK).JSON(t, &am)
		linked("amend adding PA-11's picture", am.Warnings, pa11)
		about(key, pa7, pa9, pa11)
		if p := w.text("SELECT payload FROM event WHERE type = 'decision.amended' ORDER BY seq DESC LIMIT 1"); !strings.Contains(p, pa11) {
			t.Errorf("the amendment's event does not carry about with %s: %s", pa11, p)
		}

		// Recorded on PA-7, a picture on PA-9: PA-9 joins about and gets
		// the decision's entry.
		rb := body{"idempotency_key": w.key("record"), "kind": "scope", "question": "Which receipts list the discount first?",
			"options": pictureOptions([]body{pic(on9, "", "")}, nil), "answer": body{"option": "A", "text": "Discount first."},
			"source": "Planning call", "fields": body{"tickets": []string{pa7}}}
		var rec api.DecisionRecordOut
		w.lead.Call("decision.record", apitest.P{"ws": "PA"}, rb).WantStatus(t, http.StatusCreated).JSON(t, &rec)
		linked("record", rec.Warnings, pa9)
		about(rec.Decision.Key, pa9)
		if rec.EntriesCreatedCount != 2 {
			t.Errorf("record wrote %d entries; want PA-7's and PA-9's", rec.EntriesCreatedCount)
		}
		w.Check(t)
	})
}

func violationFixes(p interface{}) string {
	raw, _ := json.Marshal(p)
	return string(raw)
}

func violationDetails(p interface{}) string { return violationFixes(p) }
