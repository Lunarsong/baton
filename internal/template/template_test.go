package template_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

type body = map[string]any

func problemOf(t *testing.T, r *apitest.Response) *problem.Problem {
	t.Helper()
	p := &problem.Problem{}
	r.JSON(t, p)
	return p
}

func fieldsNamed(p *problem.Problem) string {
	var out []string
	for _, v := range p.Violations {
		out = append(out, v.Field)
	}
	if p.Field != "" {
		out = append(out, p.Field)
	}
	return strings.Join(out, ",")
}

// bugV2 is bug report version 2 as coord-1 proposes it: environment
// required, and the seed's checklist and sections.
func bugV2(t *testing.T, w *apitest.World) body {
	t.Helper()
	var got api.TemplateGetOut
	w.Lead().Call("template.get", apitest.P{"ws": apitest.PA, "key": "bug-report"}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
	raw, _ := json.Marshal(got.Template.Fields)
	var fields []map[string]any
	_ = json.Unmarshal(raw, &fields)
	for _, f := range fields {
		if f["name"] == "environment" {
			f["required"] = true
		}
	}
	raw, _ = json.Marshal(got.Template.Sections)
	var sections []any
	_ = json.Unmarshal(raw, &sections)
	return body{"target_kind": "ticket", "target": "bug", "fields": fields, "sections": sections, "activate": true}
}

// TestTemplateProposal: coord-1 proposes bug report version 2 with
// environment required, and is refused template.edit itself (human-only);
// lead approves the identical body; a create from it without environment,
// or without its required section, is refused (slice 4 plan, section 7).
func TestTemplateProposal(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		coord := w.Agent("coord-1", "box-k", "coordinator", apitest.WithScopes("read", "write", "propose"))
		impl := w.Agent("impl-1", "box-a", "implementer")
		v2 := bugV2(t, w)

		propose := body{"idempotency_key": "PA:template:bug-report-v2", "reason": "Every bug names where it happens."}
		for k, v := range v2 {
			propose[k] = v
		}
		var made api.ProposalCreateOut
		coord.Call("template.propose", apitest.P{"ws": apitest.PA, "key": "bug-report"}, propose).WantStatus(t, http.StatusCreated).JSON(t, &made)
		coord.Call("template.edit", apitest.P{"ws": apitest.PA, "key": "bug-report"}, v2).WantProblem(t, 403, "human_only")

		var pg api.ProposalGetOut
		lead.Call("proposal.get", apitest.P{"key": made.Proposal.Key}, nil).WantStatus(t, http.StatusOK).JSON(t, &pg)
		if !strings.Contains(pg.Proposal.What, "version 1 of template bug-report") {
			t.Errorf("what %q", pg.Proposal.What)
		}
		// A body other than the one proposed is a mismatch.
		other := body{"proposal": made.Proposal.Key}
		for k, v := range v2 {
			other[k] = v
		}
		other["activate"] = false
		lead.Call("template.edit", apitest.P{"ws": apitest.PA, "key": "bug-report"}, other).WantProblem(t, 422, "proposal_mismatch")
		approve := body{"proposal": made.Proposal.Key}
		for k, v := range v2 {
			approve[k] = v
		}
		var edited api.TemplateEditOut
		lead.Call("template.edit", apitest.P{"ws": apitest.PA, "key": "bug-report"}, approve).WantStatus(t, http.StatusOK).JSON(t, &edited)
		if edited.Template.Version != 1 || edited.Template.ActiveVersion != 1 {
			t.Errorf("ack %+v", edited.Template)
		}
		var got api.TemplateGetOut
		lead.Call("template.get", apitest.P{"ws": apitest.PA, "key": "bug-report"}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		if got.Template.Version != 1 || got.Template.Proposal != made.Proposal.Key || got.Template.State != "active" || got.Template.Versions != 2 {
			t.Errorf("template %+v", got.Template)
		}

		create := func(b body) *apitest.Response {
			return impl.Call("ticket.create", apitest.P{"ws": apitest.PA}, b)
		}
		p := problemOf(t, create(body{"idempotency_key": "bug:1", "title": "Totals wrong", "template": "bug-report",
			"summary": body{"notes": "## Steps to reproduce\n1. Add a code."}}).WantStatus(t, 422))
		if p.Code != "required_fields_missing" || !strings.Contains(fieldsNamed(p), "fields.environment") {
			t.Errorf("without environment: %s %s", p.Code, fieldsNamed(p))
		}
		p = problemOf(t, create(body{"idempotency_key": "bug:2", "title": "Totals wrong", "template": "bug-report",
			"fields": body{"environment": "checkout, staging"}, "summary": body{"notes": "## Steps to reproduce\n\n## Expected\nRight."}}).WantStatus(t, 422))
		if p.Code != "required_fields_missing" || !strings.Contains(fieldsNamed(p), "section:Steps to reproduce") {
			t.Errorf("a blank section: %s %s", p.Code, fieldsNamed(p))
		}
		var out api.TicketCreateOut
		create(body{"idempotency_key": "bug:3", "title": "Totals wrong", "template": "bug-report", "fields": body{"environment": "checkout, staging"},
			"summary": body{"notes": "## Steps to reproduce\n1. Add a code.\n2. Add a gift card."}}).WantStatus(t, http.StatusCreated).JSON(t, &out)
		var tk api.TicketGetOut
		impl.Call("ticket.get", apitest.P{"key": out.Ticket.Key}, nil).WantStatus(t, http.StatusOK).JSON(t, &tk)
		if tk.Ticket.Type != "bug" {
			t.Errorf("type %q", tk.Ticket.Type)
		}
		w.Check(t)
	})
}

// TestTemplateSeedsItems: a ticket created from bug report gets its
// checklist's two items, each with what done means, in the same command
// (F7); TestVagueItemHint: an agent's vague item with no done_when gets
// the hint, and is added all the same.
func TestTemplateSeedsItems(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		var out api.TicketCreateOut
		impl.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "bug:1", "title": "Totals wrong", "template": "bug-report",
			"summary": body{"notes": "## Steps to reproduce\n1. Add a code."}}).WantStatus(t, http.StatusCreated).JSON(t, &out)
		if out.Items == nil || out.Items.Count != 2 {
			t.Fatalf("items %+v", out.Items)
		}
		var items api.ItemListOut
		impl.CallQuery("item.list", apitest.P{"key": out.Ticket.Key}, url.Values{}, nil).WantStatus(t, http.StatusOK).JSON(t, &items)
		if len(items.Items) != 2 || items.Items[0].DoneWhen == "" || items.Items[0].Text != "Reproduce the bug" || items.Items[0].Owner != "impl-1" {
			t.Errorf("items %+v", items.Items)
		}
		// With assignees, the items are the first assignee's as the ticket
		// lists them (a sorted set), not the creator's (BAT-65).
		w.Agent("rev-1", "box-b", "reviewer")
		w.Agent("rev-2", "box-c", "reviewer")
		var assigned api.TicketCreateOut
		w.Lead().Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "bug:2", "title": "Totals still wrong", "template": "bug-report",
			"assignees": []string{"rev-2", "rev-1"}, "summary": body{"notes": "## Steps to reproduce\n1. Add a code."}}).WantStatus(t, http.StatusCreated).JSON(t, &assigned)
		impl.CallQuery("item.list", apitest.P{"key": assigned.Ticket.Key}, url.Values{}, nil).WantStatus(t, http.StatusOK).JSON(t, &items)
		if len(items.Items) != 2 || items.Items[0].Owner != "rev-1" || items.Items[1].Owner != "rev-1" {
			t.Errorf("assigned ticket's items %+v, want rev-1's", items.Items)
		}
		w.Check(t)
	})
}

func TestVagueItemHint(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		var tk api.TicketCreateOut
		impl.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "t:1", "title": "Flaky checkout test"}).
			WantStatus(t, http.StatusCreated).JSON(t, &tk)
		var out api.ItemAddOut
		impl.Call("item.add", apitest.P{"key": tk.Ticket.Key}, body{"idempotency_key": "i:1", "text": "Investigate the flake"}).
			WantStatus(t, http.StatusCreated).JSON(t, &out)
		if out.Hint != "item_vague" {
			t.Errorf("hint %q", out.Hint)
		}
		var second api.ItemAddOut
		impl.Call("item.add", apitest.P{"key": tk.Ticket.Key}, body{"idempotency_key": "i:2", "text": "Investigate the timeout",
			"done_when": "The cause is named in a finding"}).WantStatus(t, http.StatusCreated).JSON(t, &second)
		if second.Hint != "" {
			t.Errorf("hint with done_when %q", second.Hint)
		}
	})
}

// TestTemplateFloor: template edits are a human's on the web, admins alone
// where templates.editors says so; a template's human-only field refuses a
// token (E4).
func TestTemplateFloor(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		pat := w.Human("pat", apitest.Member, apitest.PA)
		impl := w.Agent("impl-1", "box-a", "implementer")
		v := body{"target_kind": "ticket", "target": "task", "fields": []any{}, "sections": []any{body{"heading": "Why"}}}
		impl.Call("template.edit", apitest.P{"ws": apitest.PA, "key": "chore"}, v).WantProblem(t, 403, "human_only")
		pat.Call("template.edit", apitest.P{"ws": apitest.PA, "key": "chore"}, v).WantStatus(t, http.StatusOK)

		var cfg api.ConfigGetOut
		lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
		raw, _ := json.Marshal(cfg.Config)
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		m["templates"] = body{"editors": "admins"}
		lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": cfg.ConfigVersion, "config": m}).WantStatus(t, http.StatusOK)
		pat.Call("template.edit", apitest.P{"ws": apitest.PA, "key": "chore"}, v).WantProblem(t, 403, "access_required")

		// design-brief's owner_signoff is human-only.
		impl.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "d:1", "title": "Arcs page", "template": "design-brief",
			"fields": body{"owner_signoff": "yes"}, "summary": body{"notes": "## Problem\nToo many clicks."}}).WantProblem(t, 403, "human_only")
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"title": "Arcs page", "template": "design-brief",
			"fields": body{"owner_signoff": "Signed off."}, "summary": body{"notes": "## Problem\nToo many clicks."}}).WantStatus(t, http.StatusCreated)
	})
}

// TestImmutableField: measurement's pass_rule, once set, never changes;
// other fields do.
func TestImmutableField(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		var out api.TicketCreateOut
		impl.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "m:1", "title": "Checkout p95", "template": "measurement",
			"fields": body{"metric": "p95 latency, ms", "pass_rule": "under 300"}, "summary": body{"notes": "## Method\nTen runs."}}).
			WantStatus(t, http.StatusCreated).JSON(t, &out)
		p := problemOf(t, impl.Call("ticket.update", apitest.P{"key": out.Ticket.Key}, body{"expected_version": 1,
			"fields": body{"pass_rule": "under 400"}}).WantStatus(t, 422))
		if p.Code != "field_immutable" && !strings.Contains(fieldsNamed(p), "fields.pass_rule") {
			t.Errorf("refusal %s %s", p.Code, fieldsNamed(p))
		}
		impl.Call("ticket.update", apitest.P{"key": out.Ticket.Key}, body{"expected_version": 1, "fields": body{"metric": "p95 latency, s"}}).
			WantStatus(t, http.StatusOK)
	})
}

// TestTemplateInvalid: a version whose field contradicts the config's, or
// names a heading twice, is refused, as is a create from a retired
// template.
func TestTemplateInvalid(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		p := problemOf(t, lead.Call("template.edit", apitest.P{"ws": apitest.PA, "key": "release"}, body{"target_kind": "ticket", "target": "task",
			"fields": []any{body{"name": "head_revision", "type": "text"}, body{"name": "tier", "type": "text", "values": []string{"gold"},
				"columns": []string{"name"}}},
			"sections": []any{body{"heading": "Why"}, body{"heading": "why"}}}).
			WantStatus(t, 422))
		named := fieldsNamed(p)
		if p.Code != "template_invalid" || !strings.Contains(named, "fields[0]") || !strings.Contains(named, "sections[1].heading") ||
			!strings.Contains(named, "fields[1].values") || !strings.Contains(named, "fields[1].columns") {
			t.Errorf("refusal %s %s", p.Code, named)
		}
		var ed api.TemplateEditOut
		lead.Call("template.edit", apitest.P{"ws": apitest.PA, "key": "release"}, body{"target_kind": "ticket", "target": "task",
			"fields": []any{}, "sections": []any{}, "activate": true}).WantStatus(t, http.StatusOK).JSON(t, &ed)
		lead.Call("template.retire", apitest.P{"ws": apitest.PA, "key": "release"}, body{"expected_version": ed.Template.RowVersion,
			"reason": "Folded into the task template."}).WantStatus(t, http.StatusOK)
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"title": "x", "template": "release"}).WantProblem(t, 422, "invalid_reference")
		var list api.TemplateListOut
		lead.CallQuery("template.list", apitest.P{"ws": apitest.PA}, url.Values{"state": {"all"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
		if list.Total != 7 {
			t.Errorf("templates %d: %+v", list.Total, list.Templates)
		}
		w.Check(t)
	})
}
