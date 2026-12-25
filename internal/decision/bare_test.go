package decision_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/decision"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// bareWarnings are a reply's bare_attachment warnings by field, each field
// warned of once.
func bareWarnings(t *testing.T, what string, warnings []problem.Violation) map[string]string {
	t.Helper()
	got := map[string]string{}
	for _, v := range warnings {
		if v.Code != "bare_attachment" {
			continue
		}
		if _, twice := got[v.Field]; twice {
			t.Errorf("%s: two bare_attachment warnings on %s: %+v", what, v.Field, warnings)
		}
		got[v.Field] = v.Detail
	}
	return got
}

// imageEntry is the entry a bare_attachment warning on an option says to
// add to its images, as sent.
func imageEntry(t *testing.T, detail string) body {
	t.Helper()
	i := strings.Index(detail, `{"image":`)
	j := strings.Index(detail[max(i, 0):], "}")
	if i < 0 || j < 0 {
		t.Fatalf("%q gives no entry for the option's images", detail)
	}
	var b body
	if err := json.Unmarshal([]byte(detail[i:i+j+1]), &b); err != nil {
		t.Fatalf("%q: the images entry: %v", detail, err)
	}
	return b
}

// TestDecisionBareAttachmentIDs (R223.2, R228): a decision whose context or
// an option names attachments by bare id is kept; decision.raise, amend
// and record each reply with one bare_attachment warning for each field
// that names one, under that field (options by key, as
// options[B].explanation). In markdown, the context, each file of the
// workspace shows as a small chip, and the fix is the line that cites the
// picture. An option's text is plain, so the fix is the entry to add to
// that option's images, its caption the file's name cut to 24 characters,
// never a cite line; following it leaves no warning and the picture in
// the option. A file that is no picture is cited in the context; an id
// that is no file of the workspace stays text, with no chip promised.
// decision.get lists each id's attachment of the workspace in refs, never
// another workspace's, and nothing records a reference. Guards
// bare_attachment_warning and bare_attachment_refs.
func TestDecisionBareAttachmentIDs(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		pa7 := w.ticket()
		shot := w.InsertAttachment(t, pa7, "image/png", 640, 400, "impl-1")
		log := w.InsertAttachment(t, pa7, "text/plain", 0, 0, "impl-1")
		other := w.InsertAttachment(t, w.ticketIn("PB"), "image/png", 640, 400, "impl-1")
		name := "receipt-after-the-discount-fix & total.png"
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE attachment SET filename = ? WHERE id = ?", name, shot); err != nil {
			t.Fatal(err)
		}
		logName := w.text("SELECT filename FROM attachment WHERE id = ?", log)
		caption := []rune(name)[:24]
		entry := `{"image":"attachment:` + shot + `","caption":"` + string(caption) + `"}`

		b := w.request("", "role:owner", nil, body{"about": []string{pa7}, "context": "The receipt today: " + name + " (" + shot + ")."})
		opts := options()
		opts[0].(body)["trade_off"] = "Matches " + shot
		opts[1].(body)["explanation"] = "Gift card first, as the log " + log + " and " + other + " show."
		b["options"] = opts
		out := w.raise(w.impl, b)
		got := bareWarnings(t, "raise", out.Warnings)
		// The picture named bare is cited nowhere, so R297's
		// pictures_not_in_decision follows, listing it (R298).
		if len(got) != 3 || len(out.Warnings) != 4 || out.Warnings[3].Code != problem.CodePicturesNotInDecision ||
			!strings.Contains(out.Warnings[3].Detail, shot) || strings.Contains(out.Warnings[3].Detail, log) {
			t.Fatalf("raise: warnings %+v; want bare_attachment on fields.context, options[A].trade_off and options[B].explanation, then %s naming %s",
				out.Warnings, problem.CodePicturesNotInDecision, shot)
		}
		// Markdown: the chip, and the line that cites the picture.
		if d := got["fields.context"]; !strings.Contains(d, shot) || !strings.Contains(d, "small chip") ||
			!strings.Contains(d, "!["+name+"](attachment:"+shot+")") || strings.Contains(d, log) {
			t.Errorf("fields.context: %q; want %s alone, its chip and its cite line", d, shot)
		}
		// An option: the entry for its images, never a cite line or a chip.
		if d := got["options[A].trade_off"]; !strings.Contains(d, entry) || !strings.Contains(d, "option A") ||
			strings.Contains(d, "](attachment:") || strings.Contains(d, "chip") {
			t.Errorf("options[A].trade_off: %q; want %s in option A's images, no cite line and no chip", d, entry)
		}
		// A file that is no picture is cited in the context; an id of no
		// file of the workspace stays text.
		if d := got["options[B].explanation"]; !strings.Contains(d, log) || !strings.Contains(d, other+" is no file of this workspace") ||
			!strings.Contains(d, "!["+logName+"](attachment:"+log+") in fields.context") || strings.Contains(d, `"image"`) || strings.Contains(d, "chip") {
			t.Errorf("options[B].explanation: %q; want %s cited in fields.context and %s no file of this workspace, with no chip", d, log, other)
		}
		var ids []string
		for _, r := range w.get(w.lead, out.Decision.Key).Refs {
			ids = append(ids, r.ID)
		}
		if strings.Join(ids, ",") != shot+","+log {
			t.Errorf("decision.get refs %v; want %s then %s, never %s", ids, shot, log, other)
		}
		// The card's refs name each file, so its chips make no read (R223).
		var card api.DecisionGetOut
		w.lead.CallQuery("decision.get", apitest.P{"key": out.Decision.Key}, url.Values{"view": {"card"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &card)
		if r := card.Decision.Refs; len(r) == 0 || r[0].ID != shot || r[0].Filename != name || r[0].Kind != api.AttachmentImage || r[0].Size == 0 {
			t.Errorf("the card's refs %+v; want %s first, named %s", r, shot, name)
		}
		if n := w.count("SELECT COUNT(*) FROM attachment_ref"); n != 0 {
			t.Errorf("%d attachment_ref rows for bare ids; want none", n)
		}

		// Following the warning on option A: the id out of its text, the
		// entry in its images. No bare_attachment warning is left, only
		// R203's for option B, which shows no picture, and the picture is
		// option A's.
		var am api.DecisionAmendOut
		opts = options()
		opts[0].(body)["images"] = []body{imageEntry(t, got["options[A].trade_off"])}
		w.impl.Call("decision.amend", apitest.P{"key": out.Decision.Key}, body{"expected_version": w.get(w.lead, out.Decision.Key).Version,
			"options": opts}).WantStatus(t, http.StatusOK).JSON(t, &am)
		if len(am.Warnings) != 1 || am.Warnings[0].Code != decision.WarnPicturesMissing || am.Warnings[0].Field != "options[1].images" {
			t.Errorf("amend as the warning says: warnings %+v; want only option B's %s (R203)", am.Warnings, decision.WarnPicturesMissing)
		}
		if o := w.get(w.lead, out.Decision.Key).Options[0]; len(o.Images) != 1 || o.Images[0].Image != "attachment:"+shot || o.Images[0].Caption != string(caption) {
			t.Errorf("option A's images %+v; want %s captioned %q", o.Images, shot, string(caption))
		}

		// An amendment naming the log bare in option A's trade-off.
		am = api.DecisionAmendOut{}
		opts = options()
		opts[0].(body)["trade_off"] = "Matches " + log
		w.impl.Call("decision.amend", apitest.P{"key": out.Decision.Key}, body{"expected_version": w.get(w.lead, out.Decision.Key).Version,
			"options": opts}).WantStatus(t, http.StatusOK).JSON(t, &am)
		if got := bareWarnings(t, "amend", am.Warnings); len(got) != 1 || !strings.Contains(got["options[A].trade_off"], log) {
			t.Errorf("amend: warnings %+v; want one bare_attachment on options[A].trade_off naming %s", am.Warnings, log)
		}

		// Recorded with a picture's id in option A's label, and a context
		// naming only another workspace's id: that stays text, with no
		// chip and no fix.
		opts = options()
		opts[0].(body)["label"] = "As " + shot
		rb := body{"idempotency_key": w.key("record"), "kind": "scope", "question": "Which receipts list the discount first?",
			"options": opts, "answer": body{"option": "A", "text": "Discount first."}, "source": "Planning call",
			"fields": body{"tickets": []string{pa7}, "context": "As " + other + " shows."}}
		var rec api.DecisionRecordOut
		w.lead.Call("decision.record", apitest.P{"ws": "PA"}, rb).WantStatus(t, http.StatusCreated).JSON(t, &rec)
		got = bareWarnings(t, "record", rec.Warnings)
		if d := got["options[A].label"]; len(got) != 2 || !strings.Contains(d, entry) {
			t.Errorf("record: warnings %+v; want options[A].label giving %s", rec.Warnings, entry)
		}
		if d := got["fields.context"]; !strings.Contains(d, other) || !strings.Contains(d, "no file of this workspace") ||
			strings.Contains(d, "chip") || strings.Contains(d, "attachment:") {
			t.Errorf("record: fields.context %q; want %s as no file of this workspace, with no chip and no fix", d, other)
		}

		// A cited picture and an id in code name no id bare.
		b = w.request("", "role:owner", nil, body{"about": []string{pa7}, "context": "`" + log + "` and ![the receipt](attachment:" + shot + ")"})
		if out := w.raise(w.impl, b); len(out.Warnings) != 0 {
			t.Errorf("warnings %+v for an id in code and a cited picture", out.Warnings)
		}
		w.Check(t)
	})
}

// TestBareAttachmentGone (BAT-73): a bare id of a picture withdrawn or
// redacted is said to be so and never to be shown: the warning offers no
// images entry in an option and no cite line in the context, which the
// write would refuse, and never says the file's name. Beside a picture
// that can be shown, the entry is that one's.
func TestBareAttachmentGone(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		pa7 := w.ticket()
		withdrawn := w.InsertAttachment(t, pa7, "image/png", 640, 400, "impl-1")
		redacted := w.InsertAttachment(t, pa7, "image/png", 640, 400, "impl-1")
		shot := w.InsertAttachment(t, pa7, "image/png", 640, 400, "impl-1")
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE attachment SET filename = 'card-of-a-guest.png' WHERE id IN (?, ?)", withdrawn, redacted); err != nil {
			t.Fatal(err)
		}
		w.withdrawRow(withdrawn)
		w.RedactAttachmentRow(t, redacted)
		b := w.request("", "role:owner", nil, body{"about": []string{pa7}, "context": "The receipt before: " + withdrawn + "."})
		opts := options()
		opts[0].(body)["trade_off"] = "Matches " + redacted
		opts[1].(body)["explanation"] = "As " + withdrawn + " and " + shot + " show."
		b["options"] = opts
		got := bareWarnings(t, "raise", w.raise(w.impl, b).Warnings)
		const fix = " is withdrawn or redacted and cannot be shown. Take the id out of the text, or name another attachment."
		for field, id := range map[string]string{"fields.context": withdrawn, "options[A].trade_off": redacted} {
			if d := got[field]; !strings.HasSuffix(d, "; "+id+fix) || strings.Contains(d, "attachment:") {
				t.Errorf("%s: %q; want it to end %q, with no entry and no cite line", field, d, id+fix)
			}
		}
		d := got["options[B].explanation"]
		if !strings.Contains(d, "; "+withdrawn+" is withdrawn or redacted and cannot be shown. To show the picture in option B's card") ||
			imageEntry(t, d)["image"] != "attachment:"+shot {
			t.Errorf("options[B].explanation: %q; want %s said to be gone, and the entry for %s", d, withdrawn, shot)
		}
		opts[1].(body)["explanation"] = "As " + withdrawn + " and " + redacted + " show."
		both := w.request("", "role:owner", nil, body{"about": []string{pa7}})
		both["options"] = opts
		if d := bareWarnings(t, "raise", w.raise(w.impl, both).Warnings)["options[B].explanation"]; !strings.HasSuffix(d,
			" are withdrawn or redacted and cannot be shown. Take the ids out of the text, or name another attachment.") {
			t.Errorf("two pictures gone: %q", d)
		}
		for field, d := range got {
			if strings.Contains(d, "card-of-a-guest") {
				t.Errorf("%s names the file: %q", field, d)
			}
		}
	})
}
