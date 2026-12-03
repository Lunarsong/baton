package decision_test

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"

	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestUnrelatedToAll (R197): a request blocking a ticket that carries more
// answered human-backed decisions than unrelated_to may list (20) leaves
// them all in force with unrelated_to_all. With 25 in force on one ticket:
// 20 listed is refused, naming the other five, and 21 is invalid; the field
// raises it, leaving out only the one supersedes names; an amendment adding
// the ticket to blocks is refused without it and accepted with it. The
// stored unrelated_to and the decision.raised and decision.amended events
// name each decision the field covered.
func TestUnrelatedToAll(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk, t2 := w.ticket(), w.ticket()
		// 25 decisions answered by a person, each about tk, so each
		// answer's entry is in force on tk.
		var in []string
		for range 25 {
			k := w.raise(w.impl, w.request("scope", "role:owner", nil, body{"about": []string{tk}})).Decision.Key
			w.answered(w.lead, k, body{"kind": "option", "option": "A"})
			in = append(in, k)
		}
		raise := func(fields body) *apitest.Response {
			t.Helper()
			return w.tryRaise(w.impl, w.request("technical", "role:reviewer", []string{tk}, fields))
		}
		history := func(typ, key string) (keys []string, all bool) {
			t.Helper()
			var pl struct {
				UnrelatedTo []string `json:"unrelated_to"`
				All         bool     `json:"unrelated_to_all"`
			}
			s := w.text("SELECT payload FROM event WHERE type = ? AND payload LIKE ?", typ, `%"key":"`+key+`"%`)
			if err := json.Unmarshal([]byte(s), &pl); err != nil {
				t.Fatalf("%s of %s: %v", typ, key, err)
			}
			return pl.UnrelatedTo, pl.All
		}

		// The list's cap stays: 20 named leave five, and 21 are refused.
		p := raise(body{"unrelated_to": in[:20]}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeSupersedesOrUnrelatedRequired)
		var left []string
		extra(t, p, "in_force", &left)
		if slices.Sort(left); !slices.Equal(left, in[20:]) {
			t.Fatalf("20 named: in_force %v; want %v", left, in[20:])
		}
		raise(body{"unrelated_to": in[:21]}).WantStatus(t, http.StatusBadRequest)

		// unrelated_to_all leaves all 25 in force, and names them.
		var out struct {
			Decision struct {
				Key string `json:"key"`
			} `json:"decision"`
		}
		raise(body{"unrelated_to_all": true}).WantStatus(t, http.StatusCreated).JSON(t, &out)
		if v := w.get(w.lead, out.Decision.Key); !slices.Equal(v.UnrelatedTo, in) {
			t.Fatalf("raised with unrelated_to_all: unrelated_to %v; want %v", v.UnrelatedTo, in)
		}
		if keys, all := history("decision.raised", out.Decision.Key); !all || !slices.Equal(keys, in) {
			t.Fatalf("decision.raised: unrelated_to_all %v, unrelated_to %v; want all 25", all, keys)
		}
		// With supersedes, the one it replaces is left out.
		sup := w.raise(w.impl, w.request("technical", "role:reviewer", []string{tk}, body{"supersedes": in[0], "unrelated_to_all": true}))
		if v := w.get(w.lead, sup.Decision.Key); !slices.Equal(v.UnrelatedTo, in[1:]) {
			t.Fatalf("superseding %s: unrelated_to %v; want the other 24", in[0], v.UnrelatedTo)
		}

		// An amendment adding tk to blocks: refused without the field,
		// accepted with it, which names all 25 after the one sent.
		key := w.raise(w.impl, w.request("technical", "role:reviewer", []string{t2}, nil)).Decision.Key
		amend := func(fields body) *apitest.Response {
			t.Helper()
			return w.impl.Call("decision.amend", apitest.P{"key": key}, body{"idempotency_key": w.key("amend"),
				"expected_version": w.get(w.lead, key).Version, "fields": fields})
		}
		amend(body{"blocks": []string{t2, tk}}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeSupersedesOrUnrelatedRequired)
		amend(body{"blocks": []string{t2, tk}, "unrelated_to": in[24:], "unrelated_to_all": true}).WantStatus(t, http.StatusOK)
		want := append([]string{in[24]}, in[:24]...)
		if v := w.get(w.lead, key); !slices.Equal(v.UnrelatedTo, want) {
			t.Fatalf("amended with unrelated_to_all: unrelated_to %v; want %v", v.UnrelatedTo, want)
		}
		if keys, all := history("decision.amended", key); !all || !slices.Equal(keys, want) {
			t.Fatalf("decision.amended: unrelated_to_all %v, unrelated_to %v; want %v", all, keys, want)
		}

		// An amendment that keeps tk in blocks names the decisions in force
		// on it too, one answered since among them.
		late := w.raise(w.impl, w.request("scope", "role:owner", nil, body{"about": []string{tk}})).Decision.Key
		w.answered(w.lead, late, body{"kind": "option", "option": "A"})
		amend(body{"unrelated_to_all": true}).WantStatus(t, http.StatusOK)
		if v := w.get(w.lead, key); !slices.Equal(v.UnrelatedTo, append(want, late)) {
			t.Fatalf("amended keeping %s: unrelated_to %v; want the 25 and %s", tk, v.UnrelatedTo, late)
		}
		// Amending the superseding request still leaves out the one it replaces.
		w.impl.Call("decision.amend", apitest.P{"key": sup.Decision.Key}, body{"idempotency_key": w.key("amend"),
			"expected_version": w.get(w.lead, sup.Decision.Key).Version, "fields": body{"unrelated_to_all": true}}).WantStatus(t, http.StatusOK)
		if v := w.get(w.lead, sup.Decision.Key); slices.Contains(v.UnrelatedTo, in[0]) || !slices.Contains(v.UnrelatedTo, late) {
			t.Fatalf("amended superseding %s: unrelated_to %v; want it left out and %s named", in[0], v.UnrelatedTo, late)
		}

		// decision.record takes the field as raise does: 20 named are
		// refused, and the field leaves all 26 in force, naming them.
		record := func(fields body) *apitest.Response {
			t.Helper()
			fields["tickets"] = []string{tk}
			return w.lead.Call("decision.record", apitest.P{"ws": "PA"}, body{"idempotency_key": w.key("record"), "kind": "scope",
				"question": "Which receipts list the discount first?", "answer": body{"text": "The discount, above the gift card."},
				"source": "Planning call", "fields": fields})
		}
		record(body{"unrelated_to": in[:20]}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeSupersedesOrUnrelatedRequired)
		all := append(slices.Clone(in), late)
		record(body{"unrelated_to_all": true}).WantStatus(t, http.StatusCreated).JSON(t, &out)
		if v := w.get(w.lead, out.Decision.Key); !slices.Equal(v.UnrelatedTo, all) {
			t.Fatalf("recorded with unrelated_to_all: unrelated_to %v; want %v", v.UnrelatedTo, all)
		}
		if keys, ok := history("decision.recorded", out.Decision.Key); !ok || !slices.Equal(keys, all) {
			t.Fatalf("decision.recorded: unrelated_to_all %v, unrelated_to %v; want all 26", ok, keys)
		}
		// With supersedes, the one it replaces is left out, as a raise's is.
		record(body{"supersedes": in[1], "unrelated_to_all": true}).WantStatus(t, http.StatusCreated).JSON(t, &out)
		if v := w.get(w.lead, out.Decision.Key); slices.Contains(v.UnrelatedTo, in[1]) || !slices.Contains(v.UnrelatedTo, in[2]) {
			t.Fatalf("recorded superseding %s: unrelated_to %v; want it left out", in[1], v.UnrelatedTo)
		}
		w.Check(t)
	})
}
