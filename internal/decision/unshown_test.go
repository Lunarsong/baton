package decision_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/decision"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// picture attaches a picture called name to the ticket tk as impl-1, 7
// hours ago: too old for pictures_not_in_decision to list. The later one
// attached is the newer.
func (w *world) picture(tk, name string) string {
	w.t.Helper()
	id := w.InsertAttachment(w.t, tk, "image/png", 640, 400, "impl-1")
	w.pictures++
	if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE attachment SET filename = ?, created_seq = ?, created_at = created_at - ? WHERE id = ?",
		name, w.pictures, 7*3600*1000, id); err != nil {
		w.t.Fatal(err)
	}
	return id
}

// fresh makes a picture one attached just now.
func (w *world) fresh(id string) string {
	w.t.Helper()
	if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE attachment SET created_at = ? WHERE id = ?", w.Clock.NowMs(), id); err != nil {
		w.t.Fatal(err)
	}
	return id
}

// unshown is the one pictures_not_in_options detail among ws, or "".
func unshown(t *testing.T, ws []problem.Violation) string {
	t.Helper()
	var out []string
	for _, v := range ws {
		if v.Code == decision.WarnPicturesNotInOptions {
			if v.Field != "options" {
				t.Errorf("the warning is on %q; want options", v.Field)
			}
			out = append(out, v.Detail)
		}
	}
	if len(out) > 1 {
		t.Errorf("%d pictures_not_in_options warnings %q; want one", len(out), out)
	}
	return strings.Join(out, "\n")
}

// entriesIn are the images entries a detail gives, in order.
func entriesIn(t *testing.T, detail string) []api.DecisionImage {
	t.Helper()
	var out []api.DecisionImage
	for rest := detail; ; {
		i := strings.Index(rest, `{"image"`)
		if i < 0 {
			return out
		}
		var im api.DecisionImage
		dec := json.NewDecoder(strings.NewReader(rest[i:]))
		if err := dec.Decode(&im); err != nil {
			t.Fatalf("an entry of %q: %v", detail, err)
		}
		out = append(out, im)
		rest = rest[i+int(dec.InputOffset()):]
	}
}

// TestPicturesNotInOptions (BAT-309): a decision.raise, an agent's or a
// person's, whose question, context or options name the file of a picture
// on a ticket it blocks or is about, with images in no option, is kept with
// one pictures_not_in_options on options: the file, its ticket, and the
// decision.amend that shows it, which works as it is written; so is a
// decision.amend that leaves one so. It is no
// agent check: agent_checks refuse keeps the decision and records nothing.
// Only a live picture on the decision's own tickets counts, by its whole
// name, the newest of a name. Guard pictures_not_in_options_warning.
func TestPicturesNotInOptions(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		var cfg api.ConfigGetOut
		w.lead.Call("config.get", apitest.P{"ws": "PA"}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
		cfg.Config.AgentChecks = "refuse"
		w.lead.Call("config.change", apitest.P{"ws": "PA"}, body{"expected_version": cfg.ConfigVersion, "config": cfg.Config}).WantStatus(t, http.StatusOK)
		tk, other := w.ticket(), w.ticket()
		receipt := w.picture(tk, "Receipt-new.png")

		// Named in the question, on a ticket it only blocks.
		ask := w.request("", "role:owner", []string{tk}, body{"context": "The receipt rounds per line now."})
		ask["question"] = "Does the receipt look as in RECEIPT-new.png?"
		out := w.raise(w.impl, ask)
		d := unshown(t, out.Warnings)
		for _, want := range []string{"The text names Receipt-new.png, a picture on " + tk + ",", "decision.amend on " + out.Decision.Key,
			fmt.Sprintf("expected_version %d", out.Decision.Version), "all its options", `{"image":"attachment:` + receipt + `","caption":"Receipt-new.png"}`} {
			if !strings.Contains(d, want) {
				t.Errorf("the warning %q does not say %q", d, want)
			}
		}
		// Followed as written, it puts the picture into the option.
		entry := entriesIn(t, d)
		if len(entry) != 1 {
			t.Fatalf("the warning gives %d entries, want 1: %q", len(entry), d)
		}
		w.impl.Call("decision.amend", apitest.P{"key": out.Decision.Key}, body{"expected_version": out.Decision.Version,
			"options": pictureOptions([]body{{"image": entry[0].Image, "caption": entry[0].Caption}}, nil)}).WantStatus(t, http.StatusOK)
		if got := w.get(w.lead, out.Decision.Key).Options; len(got) < 2 || len(got[0].Images) != 1 || got[0].Images[0].Image != "attachment:"+receipt {
			t.Errorf("after the amendment the options are %+v; want %s in the first", got, receipt)
		}
		// An amendment that leaves a named file in no option is told too, at
		// the version it has then; one that shows it is not.
		plainAsk := w.raise(w.impl, w.request("", "role:owner", []string{tk}, body{"context": "The receipt rounds per line now."}))
		amend := func(version int64, more body) api.DecisionAmendOut {
			t.Helper()
			more["expected_version"] = version
			var out api.DecisionAmendOut
			w.impl.Call("decision.amend", apitest.P{"key": plainAsk.Decision.Key}, more).WantStatus(t, http.StatusOK).JSON(t, &out)
			return out
		}
		named := amend(plainAsk.Decision.Version, body{"question": "Does the receipt look as in receipt-new.png?"})
		if d := unshown(t, named.Warnings); !strings.Contains(d, fmt.Sprintf("decision.amend on %s with expected_version %d ", plainAsk.Decision.Key, named.Decision.Version)) || !strings.Contains(d, receipt) {
			t.Errorf("an amendment that names the file: %q; want %s and version %d", d, receipt, named.Decision.Version)
		}
		if d := unshown(t, amend(named.Decision.Version, body{"options": pictureOptions([]body{{"image": entry[0].Image, "caption": entry[0].Caption}}, nil)}).Warnings); d != "" {
			t.Errorf("an amendment that shows the picture: %q; want no warning", d)
		}
		if n := w.count("SELECT COUNT(*) FROM agent_check"); n != 0 {
			t.Errorf("%d agent checks recorded; want none", n)
		}

		// raised is the warning of a decision about tk whose text is text.
		raised := func(c *apitest.Client, context string, opts []any) string {
			t.Helper()
			b := w.request("", "role:owner", nil, body{"about": []string{tk}, "context": context})
			if opts != nil {
				b["options"] = opts
			}
			return unshown(t, w.raise(c, b).Warnings)
		}
		const plain = "The receipt rounds per line now."
		for _, field := range []string{"label", "explanation", "trade_off"} {
			opts := options()
			opts[1].(body)[field] = "As in receipt-new.png"
			if d := raised(w.lead, plain, opts); !strings.Contains(d, receipt) {
				t.Errorf("a person's decision naming the file in an option's %s: %q; want %s", field, d, receipt)
			}
		}

		// Several, in the text's order, the newest of a name.
		w.picture(tk, "till.jpg")
		till := w.picture(tk, "till.jpg")
		d = raised(w.impl, "Now: till.jpg. Then: `receipt-new.png`.", nil)
		if e := entriesIn(t, d); len(e) != 2 || e[0].Image != "attachment:"+till || e[1].Image != "attachment:"+receipt || !strings.Contains(d, "names 2 pictures") {
			t.Errorf("a decision naming two files: %q; want the newer till.jpg, %s, then %s", d, till, receipt)
		}

		// Silent: images in an option, no file named, part of a name, and
		// what is no live picture of its tickets.
		svg, gone, redacted := w.picture(tk, "flow.png"), w.picture(tk, "gone.png"), w.picture(tk, "secret.png")
		w.picture(other, "elsewhere.png")
		for _, q := range [][2]string{{"UPDATE attachment SET media_type = 'image/svg+xml' WHERE id = ?", svg}, {"UPDATE attachment SET withdrawn_seq = 1 WHERE id = ?", gone}} {
			if _, err := w.Store().W.ExecContext(context.Background(), q[0], q[1]); err != nil {
				t.Fatal(err)
			}
		}
		w.RedactAttachmentRow(t, redacted)
		for what, d := range map[string]string{
			"with images in an option": raised(w.impl, "As in receipt-new.png.", pictureOptions([]body{pic(till, "Till", "")}, []body{pic(till, "Till", "")})),
			"naming no file":           raised(w.impl, plain, nil),
			"naming a longer name":     raised(w.impl, "As in old-receipt-new.png.", nil),
			"naming no live picture":   raised(w.impl, "As in flow.png, gone.png, secret.png, elsewhere.png and missing.png.", nil),
		} {
			if d != "" {
				t.Errorf("a decision %s: %q; want no warning", what, d)
			}
		}
	})
}

// TestPicturesNotInOptionsTold (BAT-309): pictures_not_in_options leaves
// out a picture the decision cites, in its context or a look, and one that
// pictures_not_in_decision or bare_attachment names by its id in the same
// answer; one that pictures_not_in_decision only counts it lists. An older
// picture of a name goes with the one shown. Guard
// pictures_not_in_options_told.
func TestPicturesNotInOptionsTold(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		raise := func(tk, context string, more body) []problem.Violation {
			t.Helper()
			f := body{"about": []string{tk}, "context": context}
			for k, v := range more {
				f[k] = v
			}
			return w.raise(w.impl, w.request("", "role:owner", nil, f)).Warnings
		}
		tk := w.ticket()
		w.picture(tk, "receipt.png")
		receipt := w.picture(tk, "receipt.png")
		if d := unshown(t, raise(tk, "As in receipt.png.", nil)); !strings.Contains(d, receipt) {
			t.Fatalf("a decision that only names the file: %q; want %s", d, receipt)
		}
		if d := unshown(t, raise(tk, "As in receipt.png: ![receipt.png](attachment:"+receipt+")", nil)); d != "" {
			t.Errorf("a decision whose context cites the picture: %q; want no warning", d)
		}
		if d := unshown(t, raise(tk, "As in receipt.png.", body{"looks": []body{{"url": "https://previews.example.org/receipt.html", "label": "The receipt", "kind": "design", "image": "attachment:" + receipt}}})); d != "" {
			t.Errorf("a decision whose look shows the picture: %q; want no warning", d)
		}
		if d := unshown(t, raise(tk, "As in receipt.png, "+receipt+".", nil)); d != "" {
			t.Errorf("a decision told how to show the picture by bare_attachment: %q; want no second warning", d)
		}

		// Seven fresh ones: pictures_not_in_decision lists six.
		many := w.ticket()
		var ids, names []string
		for i := range 7 {
			names = append(names, fmt.Sprintf("view-%d.png", i))
			ids = append(ids, w.fresh(w.picture(many, names[i])))
		}
		ws := raise(many, "Compare "+strings.Join(names, ", ")+".", nil)
		listed := ""
		for _, v := range ws {
			if v.Code == problem.CodePicturesNotInDecision {
				listed = v.Detail
			}
		}
		d := unshown(t, ws)
		for i, id := range ids {
			if a, b := strings.Contains(listed, id), strings.Contains(d, id); a == b || b != (i == 6) {
				t.Errorf("picture %d of 7: pictures_not_in_decision lists it %v, pictures_not_in_options %v; want the first six in the one and the last in the other", i+1, a, b)
			}
		}
	})
}

// TestPicturesNotInOptionsBounded (BAT-309): at the write limits, in each
// script, a raise that names seven pictures with names of 200 characters
// answers with a pictures_not_in_options of at most 1 KB, which counts
// those it does not list, and one that names one picture with its entry
// whole; the rest of the answer holds its own budget (R44).
func TestPicturesNotInOptionsBounded(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		for _, s := range scripts {
			t.Run(s.name, func(t *testing.T) {
				z := newSizes2b(t, engine, s)
				var names []string
				for i := range 7 {
					names = append(names, s.text(fmt.Sprintf("%d", i), 196)+".png")
				}
				for _, name := range names {
					id := z.InsertAttachment(t, z.tickets[19], "image/png", 640, 400, apitest.LeadHandle)
					if _, err := z.Store().W.ExecContext(context.Background(), "UPDATE attachment SET filename = ? WHERE id = ?", name, id); err != nil {
						t.Fatal(err)
					}
				}
				for _, n := range []int{1, 7} {
					b := z.raiseAtBody(z.kindA, "role:"+long("v"), z.tickets, body{"context": s.text("C ", 100) + " " + strings.Join(names[1:n], " ")})
					b["question"] = names[0] + s.text(" ", 100)
					r := z.impl.Call("decision.raise", apitest.P{"ws": z.ws}, b)
					what := fmt.Sprintf("a raise naming %d", n)
					wantAckCut(t, what, r)
					var out api.DecisionRaiseOut
					r.JSON(t, &out)
					d := unshown(t, out.Warnings)
					size := core.EncodedLen(problem.Violation{Code: decision.WarnPicturesNotInOptions, Field: "options", Detail: d})
					t.Logf("%s: the warning is %d bytes, listing %d", what, size, len(entriesIn(t, d)))
					listed := len(entriesIn(t, d))
					if d == "" || size > 1024 || listed == 0 || (listed < n) != strings.Contains(d, fmt.Sprintf(" And %d more: baton call attachment.list key=%s ", n-listed, z.tickets[19])) {
						t.Errorf("%s: a warning of %d bytes listing %d: %q; want at most 1,024, those left out counted", what, size, listed, d)
					}
				}
			})
		}
	})
}
