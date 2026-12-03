package needs_test

import (
	"net/http"
	"net/url"
	"reflect"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// rowsWorld is a project, an effort in it and a task in the effort, all
// filed by lead, and a loose ticket in no arc.
type rowsWorld struct {
	*world
	project, effort, task, loose string
}

func newRowsWorld(t *testing.T, engine store.Engine) rowsWorld {
	t.Helper()
	w := newWorld(t, engine)
	create := func(b body) string {
		t.Helper()
		b["idempotency_key"] = w.key("PA:create")
		var out api.TicketCreateOut
		w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, b).WantStatus(t, http.StatusCreated).JSON(t, &out)
		return out.Ticket.Key
	}
	r := rowsWorld{world: w}
	r.project = create(body{"type": "arc", "title": "Checkout"})
	r.effort = create(body{"type": "arc", "title": "Gift cards", "parent": r.project})
	r.task = create(body{"title": "Gift card totals", "parent": r.effort})
	r.loose = w.ticket(apitest.PA, "A print view for invoices")
	return r
}

// note writes c's note on key, a minute after what came before.
func (w rowsWorld) note(c *apitest.Client, key, text string) {
	w.t.Helper()
	w.Advance(time.Minute)
	c.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": w.key(key + ":note"), "type": "note", "body": text}).
		WantStatus(w.t, http.StatusCreated)
}

// TestNeedsRowsArc (R465, R472): each needs.get row names its project or
// effort by key: a decision the ticket it blocks is in, or, blocking none,
// the first ticket it is about; a reply on a ticket in an effort the
// effort, and on the effort itself the effort; a row in no arc none. The
// read lists the effort with its parent, then the project, once each.
// Guard needs_row_arc.
func TestNeedsRowsArc(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newRowsWorld(t, engine)
		blocks := w.raise(w.impl, apitest.PA, apitest.LeadHandle, nil, w.task)
		about := w.raise(w.impl, apitest.PA, apitest.LeadHandle, body{"about": []string{w.task}})
		none := w.raise(w.impl, apitest.PA, apitest.LeadHandle, nil)
		w.note(w.coord, w.task, "Totals are drawn.")
		w.note(w.coord, w.effort, "The effort's plan is drawn.")
		w.note(w.coord, w.loose, "B fits A4.")
		out := needs(t, w.lead, nil)
		got := map[string]string{}
		for _, r := range section(t, out, api.SectionDecide).Rows {
			got[r.Object] = r.Arc
		}
		for _, r := range section(t, out, api.SectionFYI).Checks {
			if r.Source == api.CheckReply {
				got[r.Ticket] = r.Arc
			}
		}
		want := map[string]string{blocks: w.effort, about: w.effort, none: "", w.task: w.effort, w.effort: w.effort, w.loose: ""}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("the rows' arcs: %v; want %v", got, want)
		}
		arcs := []api.ArcBrief{{Key: w.effort, Title: "Gift cards", Parent: w.project}, {Key: w.project, Title: "Checkout"}}
		if !reflect.DeepEqual(out.Arcs, arcs) {
			t.Errorf("the read's arcs: %+v; want %+v", out.Arcs, arcs)
		}
		// A page of one section lists the arcs its rows name; the counts none.
		page := needs(t, w.lead, url.Values{"section": {api.SectionDecide}})
		if !reflect.DeepEqual(page.Arcs, arcs) {
			t.Errorf("Decide's page's arcs: %+v; want %+v", page.Arcs, arcs)
		}
		if counts := needs(t, w.lead, url.Values{"fields": {"counts"}}); counts.Arcs != nil {
			t.Errorf("the counts' arcs: %+v; want none", counts.Arcs)
		}
	})
}

// TestNeedsRowsTypeState (R465): a row whose subject is a ticket carries
// the ticket's type, and its state: a reply's and a mention's the
// ticket's, an approval's the state it waits in. A decision's row, whose
// subject is the decision, carries neither. Guard needs_row_type_state.
func TestNeedsRowsTypeState(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newRowsWorld(t, engine)
		approval := w.awaitingApproval(apitest.PA, "October's export")
		w.raise(w.impl, apitest.PA, apitest.LeadHandle, nil, w.task)
		w.note(w.coord, w.task, "Totals are drawn.")
		w.note(w.impl, w.loose, "@pat, layout B fits A4.")
		var task api.TicketGetOut
		w.lead.Call("ticket.get", apitest.P{"key": w.task}, nil).WantStatus(t, http.StatusOK).JSON(t, &task)
		got := map[string]string{}
		out := needs(t, w.lead, nil)
		for _, r := range section(t, out, api.SectionApprove).Rows {
			got["approval "+r.Ticket] = r.TicketType + " " + r.State
		}
		for _, r := range section(t, out, api.SectionDecide).Rows {
			got["decision "+r.Ticket] = r.TicketType + " " + r.State
		}
		for _, r := range section(t, out, api.SectionFYI).Checks {
			if r.Source == api.CheckReply && r.Ticket == w.task {
				got["reply "+r.Ticket] = r.TicketType + " " + r.State
			}
		}
		for _, r := range section(t, needs(t, w.pat, nil), api.SectionFYI).Checks {
			if r.Source == api.CheckMention {
				got["mention "+r.Ticket] = r.TicketType + " " + r.State
			}
		}
		typ := task.Ticket.Type
		want := map[string]string{"approval " + approval: typ + " awaiting-approval", "decision " + w.task: " ",
			"reply " + w.task: typ + " " + task.Ticket.State, "mention " + w.loose: typ + " backlog"}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("the rows' type and state: %v; want %v", got, want)
		}
	})
}
