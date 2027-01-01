package entry_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// askCase is one text of mdref's testdata/asks.json (R297).
type askCase struct {
	Name, Markdown, Author string
	TicketPerson           string            `json:"ticket_person"`
	OpenBy                 map[string]string `json:"open_by"`
	Want                   []struct{ Addressee, Kind, Target string }
}

func askCases(t *testing.T) []askCase {
	raw, err := os.ReadFile("../mdref/testdata/asks.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct{ Cases []askCase }
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	return file.Cases
}

// askFix is what an ask's warning holds for its kind: the command, with
// the addressee or the open question filled in. A note's reply to the
// question answer_as_note names points to that warning's command.
func askFix(kind, addressee, target string) []string {
	switch kind {
	case "answer":
		return []string{"It replies to " + addressee + "'s open question " + target + ": send it as the answer with the command the warning under type gives."}
	case "decision":
		return []string{"It offers choices", "baton call decision.raise ws=PA", `"addressee":"` + addressee + `"`}
	case "default":
		return []string{"unless told otherwise", "baton call decision.raise ws=PA", `"on_deadline":"apply_default"`, `"addressee":"` + addressee + `"`}
	}
	return []string{"baton call entry.append key=", `"fields":{"addressee":"` + addressee + `"}`, `"type":"question"`}
}

// TestAgentNoteAsksAPerson (R297): each text of asks.json an agent writes
// in a note is kept, with one ask_as_question warning under body when the
// corpus lists an ask, whose fix is the command for its kind with the
// addressee filled in, and none otherwise; a reply to the person's open
// question comes after answer_as_note, whose command sends the note as
// the answer, and both fit the reply. A person writing an ask is never
// warned. Guards: ask_as_question_warning, agent_checks_agents_only.
func TestAgentNoteAsksAPerson(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		alice := w.Human("alice", apitest.Member, apitest.PA)
		bob := w.Human("bob", apitest.Member, apitest.PA)
		impl := w.Agent("impl-1", "box-a", "implementer")
		for _, c := range askCases(t) {
			// A ticket alice filed, or one an agent filed when the text has
			// no person to speak to.
			filer := alice
			if c.TicketPerson == "" {
				filer = impl
			}
			key := w.ticket(filer, apitest.PA)
			target := ""
			if c.OpenBy["alice"] != "" {
				target = w.question(alice, key, "impl-1", "Did the rounding change the invoice totals?").ID
			}
			writer := impl
			if c.Author == "person" {
				writer = bob
			}
			out := w.noteOut(writer, key, c.Markdown)
			var asks []string
			for _, v := range out.Warnings {
				if v.Code == problem.CodeAskAsQuestion {
					asks = append(asks, v.Field+": "+v.Detail)
				}
			}
			if c.Author == "person" || len(c.Want) == 0 {
				if len(asks) != 0 {
					t.Errorf("%s: warnings %q; want none", c.Name, asks)
				}
				continue
			}
			if len(asks) != 1 || !strings.HasPrefix(asks[0], "body: body asks "+c.Want[0].Addressee+" ") {
				t.Errorf("%s: warnings %q; want one under body asking %s", c.Name, asks, c.Want[0].Addressee)
				continue
			}
			for _, want := range askFix(c.Want[0].Kind, c.Want[0].Addressee, target) {
				if !strings.Contains(asks[0], want) {
					t.Errorf("%s: warning %q; want it to hold %q", c.Name, asks[0], want)
				}
			}
			// json.Marshal quotes the note as answer_as_note's fix does
			// only while no answer-kind row holds an apostrophe: the fix
			// sends one as ' (fixJSON), and json.Marshal leaves it.
			note, _ := json.Marshal(c.Markdown)
			if c.Want[0].Kind == "answer" && (out.Warnings[0].Code != problem.CodeAnswerAsNote ||
				!strings.Contains(out.Warnings[0].Detail, `"body":`+string(note)+`,"fields":{"as_read":"`+target+`","target":"`+target+`"}`)) {
				t.Errorf("%s: warnings %+v; want answer_as_note first, sending the note to %s", c.Name, out.Warnings, target)
			}
		}
	})
}

// TestAgentHandoffAndSummaryAsk (R297): an agent's hand-off that asks a
// person in fields.stopped_at, and its summary that asks in next_step,
// are kept, each warned under that field; the person's own summary edit
// is not. Guard: ask_as_question_warning.
func TestAgentHandoffAndSummaryAsk(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		alice := w.Human("alice", apitest.Member, apitest.PA)
		impl := w.Agent("impl-1", "box-a", "implementer")
		key := w.ticket(alice, apitest.PA)
		w.Clock.Advance(time.Hour + time.Minute)
		var h api.EntryAppendOut
		w.try(impl, key, body{"type": "handoff", "fields": map[string]any{"stopped_at": "Totals fixed. @alice should the invoice round per line too?",
			"next": []string{"Rerun the cart suite"}}}).WantStatus(t, http.StatusCreated).JSON(t, &h)
		if h.Warnings = w.unheld(h.Warnings); len(h.Warnings) != 1 || h.Warnings[0].Code != problem.CodeAskAsQuestion || h.Warnings[0].Field != "fields.stopped_at" {
			t.Errorf("the hand-off's warnings: %+v; want ask_as_question under fields.stopped_at", h.Warnings)
		}
		summary := func(c *apitest.Client, next string) api.SummaryUpdateOut {
			t.Helper()
			var s api.SummaryGetOut
			c.Call("summary.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &s)
			var out api.SummaryUpdateOut
			c.Call("summary.update", apitest.P{"key": key}, body{"expected_version": s.Summary.Version, "next_step": next,
				"idempotency_key": w.key(key + ":summary")}).WantStatus(t, http.StatusOK).JSON(t, &out)
			return out
		}
		if out := summary(impl, "Switch the invoice to per-line rounding unless you say otherwise."); len(w.unheld(out.Warnings)) != 1 ||
			out.Warnings[0].Field != "next_step" || !strings.Contains(out.Warnings[0].Detail, `"on_deadline":"apply_default"`) {
			t.Errorf("the agent's summary: warnings %+v; want ask_as_question under next_step with a default", out.Warnings)
		}
		if out := summary(alice, "Do you want me to check the invoice too?"); len(out.Warnings) != 0 {
			t.Errorf("alice's summary: warnings %+v; want none", out.Warnings)
		}
	})
}

// TestAgentHandoffAsksBounded (R299): an agent's hand-off asking alice in
// its body, fields.stopped_at and three next steps is kept with at most
// three ask_as_question warnings, the last saying how many more were
// found, in at most 1 KB: one here, as two of these come to over 1 KB.
func TestAgentHandoffAsksBounded(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		alice := w.Human("alice", apitest.Member, apitest.PA)
		impl := w.Agent("impl-1", "box-a", "implementer")
		key := w.ticket(alice, apitest.PA)
		ask := "@alice should the invoice round per line or per total?"
		var h api.EntryAppendOut
		w.try(impl, key, body{"type": "handoff", "body": ask, "fields": map[string]any{"stopped_at": ask,
			"next": []string{ask, ask, ask}}}).WantStatus(t, http.StatusCreated).JSON(t, &h)
		var asks []problem.Violation
		for _, v := range h.Warnings {
			if v.Code == problem.CodeAskAsQuestion {
				asks = append(asks, v)
			}
		}
		b, _ := json.Marshal(asks)
		if len(asks) == 0 || len(asks) > 3 || len(b) > 1024 ||
			!strings.Contains(asks[len(asks)-1].Detail, fmt.Sprintf(" %d more found there", 5-len(asks))) {
			t.Errorf("five asks in a hand-off: %d bytes, %+v; want 1 to 3, the last saying how many more, in at most 1,024 bytes", len(b), asks)
		}
	})
}

// TestAgentChecksRefuse (R297): with agent_checks refuse, an agent's note
// that asks a person is refused, 422 ask_as_question, its violation the
// warning's fix, and nothing is stored; a person's note is kept. Guard:
// agent_checks_refuse.
func TestAgentChecksRefuse(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		alice := w.Human("alice", apitest.Member, apitest.PA)
		impl := w.Agent("impl-1", "box-a", "implementer")
		key := w.ticket(alice, apitest.PA)
		const ask = "Totals fixed. @alice should the receipt show the old total too?"
		warned := w.noteOut(impl, key, ask)
		var cfg api.ConfigGetOut
		w.lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
		cfg.Config.AgentChecks = "refuse"
		w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": cfg.ConfigVersion, "config": cfg.Config}).WantStatus(t, http.StatusOK)
		var p problem.Problem
		w.try(impl, key, body{"type": "note", "body": ask}).WantStatus(t, http.StatusUnprocessableEntity).JSON(t, &p)
		if p.Code != problem.CodeAskAsQuestion || len(p.Violations) != 1 || len(warned.Warnings) != 1 ||
			p.Violations[0].Detail != warned.Warnings[0].Detail || p.Violations[0].Field != "body" {
			t.Errorf("the refusal: %+v; want ask_as_question with the warning %+v", p, warned.Warnings)
		}
		var list api.EntryListOut
		w.lead.Call("entry.list", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
		notes := 0
		for _, e := range list.Entries {
			if e.Type == api.EntryNote {
				notes++
			}
		}
		if notes != 1 {
			t.Errorf("notes kept: %d; want only the warned one", notes)
		}
		w.noteOut(alice, key, "@impl-1 can you also check the invoice?")
	})
}

// TestAgentChecksRefusalFits (R297, R298): under agent_checks refuse, a
// hand-off that asks a person in its body, its stopped_at and each of
// its four next steps, at their limits in a three-byte script with "<" and
// "&" escaped six bytes, is refused within the 1,536-byte envelope: the
// headline counting all 6, the first violation whole, with its fix's
// command, the rest counted under omitted, and no warning's wording in a
// violation (R307). Guard: agent_checks_refuse.
func TestAgentChecksRefusalFits(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		alice := w.Human("alice", apitest.Member, apitest.PA)
		impl := w.Agent("impl-1", "box-a", "implementer")
		key := w.ticket(alice, apitest.PA)
		var cfg api.ConfigGetOut
		w.lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
		cfg.Config.AgentChecks = "refuse"
		w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": cfg.ConfigVersion, "config": cfg.Config}).WantStatus(t, http.StatusOK)
		ask := "@alice " + strings.Repeat("請<&", 47) + "?"
		next := []string{ask, ask, ask, ask}
		r := w.try(impl, key, body{"type": "handoff", "body": "@alice " + strings.Repeat("請<&", 60) + "?",
			"fields": map[string]any{"stopped_at": ask, "next": next}})
		var p problem.Problem
		r.WantStatus(t, http.StatusUnprocessableEntity).JSON(t, &p)
		var m map[string]json.RawMessage
		json.Unmarshal(r.Body, &m)
		if len(r.Body) > 1536 || p.Code != problem.CodeAskAsQuestion || len(p.Violations) == 0 || len(p.Violations) == 6 ||
			!strings.Contains(p.Violations[0].Detail, "entry.append") || m["omitted"] == nil || !strings.Contains(p.Detail, ": 6 found;") {
			t.Errorf("a %d-byte refusal: %s; want ask_as_question within 1,536 bytes, 6 found, the first fix whole, the rest omitted", len(r.Body), r.Body)
		}
		for _, v := range p.Violations {
			if strings.Contains(v.Detail, "more found there") || strings.Contains(v.Detail, "once these are fixed") {
				t.Errorf("a refusal's violation %q; want no warning's wording", v.Detail)
			}
		}
	})
}
